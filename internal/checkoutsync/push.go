package checkoutsync

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/withheld"
)

const (
	rsyncPartial      = 23
	rsyncVanished     = 24
	fromPushingSender = "rsync: [sender] "
)

var stoppedHere = regexp.MustCompile(`\(code 20\) at rsync\.c\(\d+\) \[sender=`)

var gitScratch = []string{
	"--exclude=/objects/incoming-*/",
	"--exclude=/objects/tmp_objdir-*/",
	"--exclude=/objects/pack/tmp_*",
	"--exclude=/objects/pack/.tmp-*",
	"--exclude=tmp_obj_*",
	"--exclude=*.lock",
}

func MirrorPath(mirrors string, c project.Checkout) string {
	return path.Join(mirrors, c.Root)
}

type Pushed struct {
	Withheld []string
}

type CopyError struct {
	Cause error
	Took  time.Duration
}

func (e *CopyError) Error() string { return e.Cause.Error() }

func (e *CopyError) Unwrap() error { return e.Cause }

func Push(t Target) (Pushed, error) {
	var out Pushed
	b, unlock, err := lockBase(t)
	if err != nil {
		return out, err
	}
	defer unlock()
	list, err := listCheckout(t.Checkout.Root, t.Withheld)
	if err != nil {
		return out, err
	}
	if !t.WithheldAllowed {
		var sent []string
		for p, e := range b.Files {
			if e.Withheld || t.Withheld.Withholds(p) {
				sent = append(sent, p)
				delete(b.Files, p)
			}
		}
		began := time.Now()
		if err := removeFromMirror(t.Machine, t.Helper, t.Mirror, sent); err != nil {
			return out, &CopyError{Cause: err, Took: time.Since(began)}
		}
	}
	listed := make(map[string]bool, len(list))
	var changed, unchanged []string
	for _, p := range list {
		withholds := t.Withheld.Withholds(p)
		if withholds && !t.WithheldAllowed {
			out.Withheld = append(out.Withheld, p)
			continue
		}
		listed[p] = true
		cached, known := b.Files[p]
		v, s, err := senderVersion(filepath.Join(t.Checkout.Root, p), cached)
		if err != nil {
			return out, err
		}
		switch {
		case v == "":
			changed = append(changed, p)
			delete(b.Files, p)
		case known && cached.Version == v:
			unchanged = append(unchanged, p)
			cached.Seen, cached.SeenVersion, cached.Withheld = s, v, withholds
			b.Files[p] = cached
		default:
			changed = append(changed, p)
			b.Files[p] = entry{Version: v, Mirror: s.mirror(p), Seen: s, SeenVersion: v, Withheld: withholds}
		}
	}
	for p, cached := range b.Files {
		if listed[p] {
			continue
		}
		file := filepath.Join(t.Checkout.Root, p)
		v, _, err := senderVersion(file, cached)
		if err != nil {
			return out, err
		}
		if v == "" {
			if _, err := os.Lstat(file); !errors.Is(err, syscall.ENOTDIR) {
				changed = append(changed, p)
			}
			delete(b.Files, p)
		}
	}
	senderGit, err := gitFingerprint(t.Checkout.CommonDir)
	if err != nil {
		return out, err
	}
	began := time.Now()
	mirror, err := probeMirror(t, unchanged)
	if err != nil {
		return out, &CopyError{Cause: err, Took: time.Since(began)}
	}
	if senderGit == "" || mirror.Git != senderGit {
		if err := pushGit(t); err != nil {
			return out, err
		}
	}
	if err := copyToMirror(t, changed, "--delete-missing-args", "--force"); err != nil {
		return out, err
	}
	if err := copyToMirror(t, mirror.Missing, "--ignore-existing", "--ignore-missing-args"); err != nil {
		return out, err
	}
	return out, b.save()
}

func pushGit(t Target) error {
	c := t.Checkout
	args := append([]string{"--archive", "--delete", "--mkpath"}, gitScratch...)
	args = append(args, c.CommonDir+"/", t.Machine.RsyncPath(path.Join(t.Mirrors, c.CommonDir)+"/"))
	return rsyncDirs(t, "copying "+c.CommonDir+" to the Machine "+t.Machine.Name, args...)
}

func listCheckout(root string, rules withheld.Rules) ([]string, error) {
	list, err := gitList(root, append([]string{"--cached", "--others", "--exclude-standard"}, dependencyExcludes()...)...)
	if err != nil {
		return nil, err
	}
	ignored, err := gitList(root, append([]string{"--others", "--ignored", "--exclude-standard", "--directory", "--"}, rules.Pathspecs()...)...)
	if err != nil {
		return nil, err
	}
	for _, p := range ignored {
		if !rules.Withholds(p) {
			continue
		}
		if !strings.HasSuffix(p, "/") {
			list = append(list, p)
			continue
		}
		inside, err := filesIn(root, p)
		if err != nil {
			return nil, err
		}
		list = append(list, inside...)
	}
	return list, nil
}

func WithheldFiles(root string, rules withheld.Rules) ([]string, error) {
	list, err := listCheckout(root, rules)
	return slices.DeleteFunc(list, func(p string) bool { return !rules.Withholds(p) }), err
}

func gitList(root string, args ...string) ([]string, error) {
	cmd := exec.Command("git", append([]string{"ls-files", "-z"}, args...)...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("listing the files of %s: %w", root, err)
	}
	var list []string
	for p := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if p != "" && !IsConflictCopy(p) && !inDependencyFolder(p) {
			list = append(list, p)
		}
	}
	return list, nil
}

func filesIn(root, folder string) ([]string, error) {
	var list []string
	err := filepath.WalkDir(filepath.Join(root, folder), func(file string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err == nil && d.IsDir() && (isDependencyFolder(d.Name()) || IsConflictCopy(d.Name())) {
			return filepath.SkipDir
		}
		if err != nil || d.IsDir() || IsConflictCopy(d.Name()) {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		list = append(list, filepath.ToSlash(rel))
		return nil
	})
	return list, err
}

func copyToMirror(t Target, files []string, options ...string) error {
	if len(files) == 0 {
		return nil
	}
	args := append(options, "--mkpath", t.Checkout.Root+"/", t.Machine.RsyncPath(t.Mirror+"/"))
	return rsync(t, files, "copying "+t.Checkout.Root+" to the Machine "+t.Machine.Name, args...)
}

func rsync(t Target, files []string, doing string, args ...string) error {
	cmd := exec.Command("rsync", append([]string{"--archive", "--modify-window=-1", silenceLimit(), "--from0", "--files-from=-", "--rsh", t.Machine.RsyncShell(), "--rsync-path", helper.RsyncPath(t.Helper, t.Mirror, t.Uses())}, args...)...)
	cmd.Stdin = strings.NewReader(strings.Join(files, "\x00") + "\x00")
	return copied(cmd, doing)
}

func rsyncDirs(t Target, doing string, args ...string) error {
	return copied(exec.Command("rsync", append([]string{"--modify-window=-1", silenceLimit(), "--rsh", t.Machine.RsyncShell(), "--rsync-path", helper.RsyncPath(t.Helper, t.Mirror, t.Uses())}, args...)...), doing)
}

func silenceLimit() string {
	return "--timeout=" + strconv.Itoa(max(1, int(helper.LostAfter.Seconds())))
}

func copied(cmd *exec.Cmd, doing string) error {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	began := time.Now()
	err := cmd.Run()
	took := time.Since(began)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit) && exit.ExitCode() == rsyncVanished:
		return nil
	}
	said := strings.TrimSpace(stderr.String())
	failure := fmt.Errorf("%s: %w\n%s", doing, err, said)
	if exit == nil || !exit.Exited() || stoppedHere.MatchString(said) || exit.ExitCode() == rsyncPartial && strings.Contains(said, fromPushingSender) {
		return failure
	}
	return &CopyError{Cause: failure, Took: took}
}
