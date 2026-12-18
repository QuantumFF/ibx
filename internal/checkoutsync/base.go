package checkoutsync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/withheld"
)

const ConflictSuffix = ".ibx-conflict"

func (t Target) Uses() []string {
	return []string{path.Join(t.Mirrors, t.Checkout.CommonDir)}
}

type Target struct {
	Machine         remote.Machine
	Helper          string
	Checkout        project.Checkout
	Mirrors         string
	Mirror          string
	State           string
	Withheld        withheld.Rules
	WithheldAllowed bool
}

func IsConflictCopy(name string) bool {
	return slices.ContainsFunc(strings.Split(name, "/"), isConflictName)
}

func isConflictName(name string) bool {
	at := strings.LastIndex(name, ConflictSuffix)
	if at < 0 {
		return false
	}
	rest := name[at+len(ConflictSuffix):]
	number, numbered := strings.CutPrefix(rest, ".")
	return rest == "" || numbered && number != "" && strings.Trim(number, "0123456789") == ""
}

type senderStat struct {
	Size  int64 `json:"size"`
	MTime int64 `json:"mtime"`
	CTime int64 `json:"ctime"`
	Kind  Kind  `json:"kind"`
}

type entry struct {
	Version     string     `json:"version"`
	Mirror      Stat       `json:"mirror"`
	Seen        senderStat `json:"seen"`
	SeenVersion string     `json:"seen_version"`
	Withheld    bool       `json:"withheld,omitempty"`
}

type base struct {
	Machine string           `json:"machine"`
	Project string           `json:"project"`
	Mirror  string           `json:"mirror"`
	Since   int64            `json:"since"`
	Files   map[string]entry `json:"files"`
	path    string
}

func (t Target) basePath() string {
	return basePathOf(t.State, t.Machine.Name, t.Mirror)
}

func basePathOf(state, machine, mirror string) string {
	sum := sha256.Sum256([]byte(machine + "\n" + mirror))
	return filepath.Join(state, "sync", hex.EncodeToString(sum[:])[:16]+".json")
}

func lockBase(t Target) (*base, func(), error) {
	b, unlock, err := lockBaseFile(t.basePath())
	if err != nil {
		return nil, nil, err
	}
	b.Machine, b.Project, b.Mirror = t.Machine.Name, t.Checkout.ProjectID, t.Mirror
	return b, unlock, nil
}

func lockBaseFile(file string) (*base, func(), error) {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, nil, err
	}
	lock, err := os.OpenFile(file+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		_ = lock.Close()
		return nil, nil, fmt.Errorf("locking %s: %w", file, err)
	}
	unlock := func() { _ = lock.Close() }
	b := &base{Files: map[string]entry{}, path: file}
	data, err := os.ReadFile(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		unlock()
		return nil, nil, err
	default:
		if err := decodeBase(file, data, b); err != nil {
			unlock()
			return nil, nil, err
		}
	}
	return b, unlock, nil
}

func decodeBase(file string, data []byte, b *base) error {
	if err := json.Unmarshal(data, b); err != nil {
		return fmt.Errorf("reading %s: %w", file, err)
	}
	if b.Files == nil {
		b.Files = map[string]entry{}
	}
	maps.DeleteFunc(b.Files, func(p string, _ entry) bool { return IsConflictCopy(p) })
	return nil
}

func (b *base) save() error {
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	partial := b.path + ".partial"
	if err := os.WriteFile(partial, data, 0o600); err != nil {
		return err
	}
	return os.Rename(partial, b.path)
}

func statSender(file string) (senderStat, bool, error) {
	info, err := os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return senderStat{}, false, nil
	}
	if err != nil {
		return senderStat{}, false, err
	}
	kind, ok := kindOf(info)
	if !ok {
		return senderStat{}, false, nil
	}
	s := senderStat{Size: info.Size(), MTime: info.ModTime().UnixNano(), Kind: kind}
	if sys, ok := info.Sys().(*syscall.Stat_t); ok {
		s.CTime = sys.Ctim.Nano()
	}
	return s, true, nil
}

func (s senderStat) mirror(path string) Stat {
	return Stat{Path: path, Size: s.Size, MTime: s.MTime, Kind: s.Kind}
}

func senderVersion(file string, cached entry) (string, senderStat, error) {
	s, ok, err := statSender(file)
	if err != nil || !ok {
		return "", s, err
	}
	if cached.SeenVersion != "" && cached.Seen == s {
		return cached.SeenVersion, s, nil
	}
	v, err := version(file, s.Kind)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return "", s, nil
	}
	return v, s, err
}

func version(file string, kind Kind) (string, error) {
	sum := sha256.New()
	if kind == KindLink {
		target, err := os.Readlink(file)
		if err != nil {
			return "", err
		}
		sum.Write([]byte(target))
	} else {
		f, err := os.Open(file)
		if err != nil {
			return "", err
		}
		defer func() { _ = f.Close() }()
		if _, err := io.Copy(sum, f); err != nil {
			return "", err
		}
	}
	return string(kind) + ":" + hex.EncodeToString(sum.Sum(nil)), nil
}

func ForgetMachine(state, machine string) error {
	bases, err := filepath.Glob(filepath.Join(state, "sync", "*.json"))
	if err != nil {
		return err
	}
	var problems []error
	for _, file := range bases {
		if err := forgetBaseOf(file, machine); err != nil {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

func ForgetMirror(state, machine, mirror string) error {
	file := basePathOf(state, machine, mirror)
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return forgetBaseOf(file, machine)
}

func forgetBaseOf(file, machine string) error {
	b, unlock, err := lockBaseFile(file)
	if err != nil {
		return err
	}
	defer unlock()
	if b.Machine != machine {
		return nil
	}
	if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Remove(file + ".lock")
}
