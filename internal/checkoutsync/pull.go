package checkoutsync

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/remote"
)

const clockSlack = 2 * time.Second

type Conflict struct {
	File    string
	RunCopy string
}

type Returned struct {
	Changed   []string
	Deleted   []string
	Conflicts []Conflict
	Kept      []string
}

func Pull(t Target, returnedFolders []string) (Returned, error) {
	var out Returned
	b, unlock, err := lockBase(t)
	if err != nil {
		return out, err
	}
	defer unlock()
	result, err := scanMirror(t, b)
	if err != nil {
		return out, err
	}
	candidates, err := wanted(t.Checkout.Root, b, withoutWithheld(t, b, result.Changed), returnedFolders)
	if err != nil {
		return out, err
	}
	staging, err := stagingFolder(t.Checkout.Root)
	if err != nil {
		return out, err
	}
	defer func() { _ = os.RemoveAll(staging) }()
	if err := fetch(t, candidates, staging); err != nil {
		return out, err
	}
	for _, p := range result.Missing {
		if withholds(t, b, p) {
			continue
		}
		if err := applyDeletion(t.Checkout.Root, p, b, &out); err != nil {
			return out, err
		}
	}
	for _, s := range candidates {
		if err := apply(t.Checkout.Root, staging, s, b, &out); err != nil {
			return out, err
		}
	}
	b.Since = result.Started - clockSlack.Nanoseconds()
	return out, b.save()
}

func scanMirror(t Target, b *base) (ScanResult, error) {
	req := ScanRequest{Root: t.Mirror, Since: b.Since}
	for p, e := range b.Files {
		known := e.Mirror
		known.Path = p
		req.Known = append(req.Known, known)
	}
	body, err := json.Marshal(req)
	if err != nil {
		return ScanResult{}, err
	}
	answer, err := t.Machine.Run("exec "+remote.Quote(t.Helper)+" helper scan", strings.NewReader(string(body)))
	if err != nil {
		return ScanResult{}, fmt.Errorf("looking for files the Run changed: %w", err)
	}
	var result ScanResult
	if err := json.Unmarshal([]byte(answer), &result); err != nil {
		return ScanResult{}, fmt.Errorf("the helper on %s answered the scan with %q: %w", t.Machine.Name, answer, err)
	}
	return result, nil
}

func withholds(t Target, b *base, p string) bool {
	return b.Files[p].Withheld || t.Withheld.Withholds(p)
}

func withoutWithheld(t Target, b *base, changed []Stat) []Stat {
	var out []Stat
	for _, s := range changed {
		if !withholds(t, b, s.Path) {
			out = append(out, s)
		}
	}
	return out
}

func wanted(root string, b *base, changed []Stat, returnedFolders []string) ([]Stat, error) {
	var out, unknown []Stat
	for _, s := range changed {
		_, known := b.Files[s.Path]
		switch {
		case known || inFolders(s.Path, returnedFolders):
			out = append(out, s)
		default:
			unknown = append(unknown, s)
		}
	}
	if len(unknown) == 0 {
		return out, nil
	}
	paths := make([]string, len(unknown))
	for i, s := range unknown {
		paths[i] = s.Path
	}
	ignored, err := ignoredByGit(root, paths)
	if err != nil {
		return nil, err
	}
	for _, s := range unknown {
		if !ignored[s.Path] {
			out = append(out, s)
		}
	}
	return out, nil
}

func inFolders(p string, folders []string) bool {
	for _, f := range folders {
		f = path.Clean(f)
		if f == "." || p == f || strings.HasPrefix(p, f+"/") {
			return true
		}
	}
	return false
}

func ignoredByGit(root string, paths []string) (map[string]bool, error) {
	cmd := exec.Command("git", "check-ignore", "-z", "--stdin")
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(strings.Join(paths, "\x00") + "\x00")
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		err = nil
	}
	if err != nil {
		return nil, fmt.Errorf("asking git which files it ignores in %s: %w", root, err)
	}
	ignored := map[string]bool{}
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p != "" {
			ignored[p] = true
		}
	}
	return ignored, nil
}

func stagingFolder(root string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--absolute-git-dir")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("finding the git folder of %s: %w", root, err)
	}
	return os.MkdirTemp(strings.TrimSpace(string(out)), "ibx-returning-")
}

func fetch(t Target, files []Stat, staging string) error {
	if len(files) == 0 {
		return nil
	}
	paths := make([]string, len(files))
	for i, s := range files {
		paths[i] = s.Path
	}
	return rsync(t, paths, "copying the Run's files back from the Machine "+t.Machine.Name,
		"--ignore-missing-args", t.Machine.RsyncPath(t.Mirror+"/"), staging+"/")
}

func apply(root, staging string, s Stat, b *base, out *Returned) error {
	staged := filepath.Join(staging, s.Path)
	info, err := os.Lstat(staged)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	kind, ok := kindOf(info)
	if !ok {
		return nil
	}
	runVersion, err := version(staged, kind)
	if err != nil {
		return err
	}
	before := b.Files[s.Path]
	settled := entry{Version: runVersion, Mirror: s}
	if runVersion == before.Version {
		settled.Seen, settled.SeenVersion = before.Seen, before.SeenVersion
		b.Files[s.Path] = settled
		return nil
	}
	blocking, err := blocker(root, s.Path)
	if err != nil {
		return err
	}
	if blocking != "" {
		file := filepath.Join(root, filepath.FromSlash(blocking))
		inside := strings.TrimPrefix(strings.TrimPrefix(s.Path, blocking), "/")
		runCopy, err := conflictCopy(file, inside)
		if err != nil {
			return err
		}
		if err := place(staged, filepath.Join(runCopy, filepath.FromSlash(inside))); err != nil {
			return err
		}
		if !slices.ContainsFunc(out.Conflicts, func(c Conflict) bool { return c.RunCopy == runCopy }) {
			out.Conflicts = append(out.Conflicts, Conflict{File: file, RunCopy: runCopy})
		}
		b.Files[s.Path] = settled
		return nil
	}
	target := filepath.Join(root, s.Path)
	senderVer, _, err := senderVersion(target, before)
	if err != nil {
		return err
	}
	now := runVersion
	switch senderVer {
	case runVersion:
	case before.Version:
		if err := place(staged, target); err != nil {
			return err
		}
		out.Changed = append(out.Changed, s.Path)
	default:
		runCopy, err := conflictCopy(target, "")
		if err != nil {
			return err
		}
		if err := place(staged, runCopy); err != nil {
			return err
		}
		out.Conflicts = append(out.Conflicts, Conflict{File: target, RunCopy: runCopy})
		now = senderVer
	}
	seen, ok, err := statSender(target)
	if err != nil {
		return err
	}
	if ok {
		settled.Seen, settled.SeenVersion = seen, now
	}
	b.Files[s.Path] = settled
	return nil
}

func conflictCopy(file, inside string) (string, error) {
	folder := inside != ""
	for n := 1; ; n++ {
		name := file + ConflictSuffix
		if n > 1 {
			name += "." + strconv.Itoa(n)
		}
		info, err := os.Lstat(name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return name, nil
		case err != nil:
			return "", err
		case info.IsDir() != folder:
			continue
		case !folder:
			return name, nil
		}
		blocking, err := blocker(name, inside)
		if err != nil {
			return "", err
		}
		if blocking == "" {
			return name, nil
		}
	}
}

func blockingParent(root, p string) (string, error) {
	parts := strings.Split(p, "/")
	for i := 1; i < len(parts); i++ {
		prefix := path.Join(parts[:i]...)
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(prefix)))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return "", nil
		case err != nil:
			return "", err
		case !info.IsDir():
			return prefix, nil
		}
	}
	return "", nil
}

func blocker(root, p string) (string, error) {
	if prefix, err := blockingParent(root, p); err != nil || prefix != "" {
		return prefix, err
	}
	file := filepath.Join(root, filepath.FromSlash(p))
	info, err := os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(file)
	if err != nil || len(entries) == 0 {
		return "", err
	}
	return p, nil
}

func place(staged, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if info, err := os.Lstat(target); err == nil && info.IsDir() {
		if err := os.Remove(target); err != nil {
			return err
		}
	}
	err := os.Rename(staged, target)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	return copyFile(staged, target)
}

func copyFile(from, to string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	partial := to + ".ibx-partial"
	if info.Mode()&fs.ModeSymlink != 0 {
		link, err := os.Readlink(from)
		if err != nil {
			return err
		}
		if err := os.Symlink(link, partial); err != nil {
			return err
		}
		return os.Rename(partial, to)
	}
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenFile(partial, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	if err := os.Chtimes(partial, info.ModTime(), info.ModTime()); err != nil {
		return err
	}
	return os.Rename(partial, to)
}

func applyDeletion(root, p string, b *base, out *Returned) error {
	before := b.Files[p]
	delete(b.Files, p)
	if prefix, err := blockingParent(root, p); err != nil || prefix != "" {
		return err
	}
	target := filepath.Join(root, p)
	senderVer, _, err := senderVersion(target, before)
	switch {
	case err != nil:
		return err
	case senderVer == "":
	case senderVer == before.Version:
		if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		out.Deleted = append(out.Deleted, p)
	default:
		out.Kept = append(out.Kept, target)
	}
	return nil
}

func (r Returned) Messages() []string {
	var messages []string
	for _, c := range r.Conflicts {
		messages = append(messages, fmt.Sprintf("the Run changed %s, and so did you after it was sent; yours stays, and the Run's version is in %s", c.File, c.RunCopy))
	}
	for _, k := range slices.Sorted(slices.Values(r.Kept)) {
		messages = append(messages, fmt.Sprintf("the Run deleted %s, and you changed it after it was sent, so it stays", k))
	}
	return messages
}
