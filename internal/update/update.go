package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/dirs"
)

const (
	runningProgram = "/proc/self/exe"
	stagingPrefix  = ".ibx-update-"
	startLimit     = 10 * time.Second
	writable       = 2
)

var architectures = []string{"amd64", "arm64"}

type Updater struct {
	version string
	program string
	state   string
	units   string
}

func New(version string, d dirs.Dirs) (Updater, error) {
	program, err := os.Executable()
	if err != nil {
		return Updater{}, err
	}
	return Updater{version: version, program: program, state: d.State, units: d.Units}, nil
}

type Status struct {
	Running   string
	Installed string
	Program   string
	Refusal   string
	Automatic bool
	Checked   time.Time
	Updated   time.Time
	Problem   string
	Previous  string
	Skipping  bool
	Unsigned  bool
}

func (u Updater) Status() (Status, error) {
	r, err := u.load()
	if err != nil {
		return Status{}, err
	}
	s := Status{
		Running: u.version, Installed: u.version, Program: u.program, Automatic: u.automatic(),
		Checked: r.Checked, Updated: r.Updated, Problem: r.Problem, Skipping: r.Skipped != "", Unsigned: r.Unsigned,
	}
	if err := u.refusal(); err != nil {
		s.Refusal = err.Error()
	}
	if u.replaced() {
		s.Installed = u.installed()
	}
	if exists(u.program + dirs.PreviousBuild) {
		s.Previous = r.Previous
	}
	return s, nil
}

func (u Updater) Install() (string, error) {
	return u.check(false)
}

func (u Updater) InstallUnlessSkipped() (string, error) {
	return u.check(true)
}

func (u Updater) check(automatic bool) (string, error) {
	if err := u.refusal(); err != nil {
		return "", err
	}
	unlock, err := u.lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	r, err := u.load()
	if err != nil {
		return "", err
	}
	said, err := u.install(&r, automatic)
	r.Checked, r.Problem = time.Now(), ""
	if err != nil {
		r.Problem = err.Error()
	}
	return said, errors.Join(err, u.save(r))
}

func (u Updater) install(r *record, automatic bool) (string, error) {
	staging, err := u.stage()
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(staging) }()
	sums, err := fetchSums(staging)
	if err != nil {
		return "", err
	}
	stale, err := u.stale(sums)
	if err != nil {
		return "", err
	}
	switch {
	case len(stale) == 0:
		r.Skipped = ""
		if automatic {
			return "", nil
		}
		return "This is already the newest build of ibx.", nil
	case automatic && r.Skipped == sums[releaseFile(runtime.GOARCH)]:
		return "", nil
	}
	for _, f := range stale {
		if err := fetchBuild(staging, f.name, sums[f.name]); err != nil {
			return "", err
		}
	}
	signed, err := checkProvenance(staging, stale)
	if err != nil {
		return "", err
	}
	before := u.installed()
	if !slices.ContainsFunc(stale, func(f file) bool { return f.path == u.program }) {
		if err := swap(staging, stale); err != nil {
			return "", err
		}
		r.Unsigned = r.Unsigned || !signed
		return fmt.Sprintf("Updated the programs for other processors beside ibx %s.", before), nil
	}
	after, err := versionOf(filepath.Join(staging, releaseFile(runtime.GOARCH)))
	if err != nil {
		return "", fmt.Errorf("the new build doesn't start, so ibx stays at %s: %w", before, err)
	}
	if err := swap(staging, stale); err != nil {
		return "", err
	}
	r.PreviousUnsigned, r.Unsigned = r.Unsigned, !signed
	r.Previous, r.Updated, r.Skipped = before, time.Now(), ""
	return fmt.Sprintf("Updated ibx from %s to %s.", before, after), nil
}

func (u Updater) stage() (string, error) {
	folder := filepath.Dir(u.program)
	abandoned, err := filepath.Glob(filepath.Join(folder, stagingPrefix+"*"))
	if err != nil {
		return "", err
	}
	for _, path := range abandoned {
		if err := os.RemoveAll(path); err != nil {
			return "", err
		}
	}
	return os.MkdirTemp(folder, stagingPrefix)
}

func (u Updater) installed() string {
	if !u.replaced() {
		return u.version
	}
	version, err := versionOf(u.program)
	if err != nil {
		return "of an unknown version"
	}
	return version
}

func (u Updater) RollBack() (string, error) {
	if err := u.refusal(); err != nil {
		return "", err
	}
	unlock, err := u.lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	r, err := u.load()
	if err != nil {
		return "", err
	}
	previous := u.program + dirs.PreviousBuild
	if !exists(previous) {
		return "", errors.New("ibx keeps no earlier build to go back to")
	}
	left, err := sumOf(u.program)
	if err != nil {
		return "", err
	}
	version, err := versionOf(previous)
	if err != nil {
		return "", fmt.Errorf("the earlier build doesn't start: %w", err)
	}
	for _, f := range u.files() {
		if err := os.Rename(f.path+dirs.PreviousBuild, f.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	r.Previous, r.Updated, r.Skipped, r.Problem = "", time.Now(), left, ""
	r.Unsigned, r.PreviousUnsigned = r.PreviousUnsigned, false
	if err := u.save(r); err != nil {
		return "", err
	}
	return fmt.Sprintf("Went back to ibx %s. Automatic updates skip the build you left and wait for a newer one.", version), nil
}

type file struct {
	name string
	path string
}

func releaseFile(arch string) string {
	return "ibx-linux-" + arch
}

func (u Updater) files() []file {
	var files []file
	for _, arch := range architectures {
		name := releaseFile(arch)
		beside := filepath.Join(filepath.Dir(u.program), name)
		if arch != runtime.GOARCH && exists(beside) {
			files = append(files, file{name: name, path: beside})
		}
	}
	return append(files, file{name: releaseFile(runtime.GOARCH), path: u.program})
}

func (u Updater) stale(sums map[string]string) ([]file, error) {
	var stale []file
	for _, f := range u.files() {
		want, ok := sums[f.name]
		if !ok {
			return nil, fmt.Errorf("the newest build has no %s", f.name)
		}
		sum, err := sumOf(f.path)
		if err != nil {
			return nil, err
		}
		if sum != want {
			stale = append(stale, f)
		}
	}
	return stale, nil
}

func (u Updater) development() error {
	if u.version == dirs.DevelopmentVersion {
		return errors.New("this is a development build of ibx, which doesn't update itself")
	}
	return nil
}

func (u Updater) refusal() error {
	if err := u.development(); err != nil {
		return err
	}
	if folder := filepath.Dir(u.program); syscall.Access(folder, writable) != nil {
		return fmt.Errorf("ibx can't change files in %s, so update it the way you installed it", folder)
	}
	return nil
}

func (u Updater) replaced() bool {
	running, err := os.Stat(runningProgram)
	if err != nil {
		return false
	}
	installed, err := os.Stat(u.program)
	return err != nil || !os.SameFile(running, installed)
}

func swap(staging string, files []file) error {
	for _, f := range files {
		if err := keepPrevious(staging, f); err != nil {
			return fmt.Errorf("keeping the build before this one: %w", err)
		}
	}
	for _, f := range files {
		if err := os.Rename(filepath.Join(staging, f.name), f.path); err != nil {
			return err
		}
	}
	return nil
}

func keepPrevious(staging string, f file) error {
	from, err := os.Open(f.path)
	if err != nil {
		return err
	}
	defer func() { _ = from.Close() }()
	copied := filepath.Join(staging, f.name+dirs.PreviousBuild)
	to, err := os.OpenFile(copied, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(to, from)
	if err := errors.Join(err, to.Close()); err != nil {
		return err
	}
	return os.Rename(copied, f.path+dirs.PreviousBuild)
}

func versionOf(program string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), startLimit)
	defer cancel()
	out, err := exec.CommandContext(ctx, program, "version").Output()
	if err != nil {
		return "", err
	}
	version, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "ibx ")
	if !ok {
		return "", fmt.Errorf("it answered `version` with %q", out)
	}
	return version, nil
}

func sumOf(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
