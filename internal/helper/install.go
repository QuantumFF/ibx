package helper

import (
	"crypto/rand"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/remote"
)

var architectures = map[string]string{
	"x86_64":  "amd64",
	"aarch64": "arm64",
	"arm64":   "arm64",
}

const runningProgram = "/proc/self/exe"

type Plan struct {
	Machine remote.Machine
	System  string
	Binary  string
	Size    int64
	Path    string
	Present bool
}

type UnsupportedError struct {
	Message string
}

func (e *UnsupportedError) Error() string { return e.Message }

func Install(m remote.Machine, helpersDir string) (string, error) {
	p, err := PlanInstall(m, helpersDir)
	if err != nil {
		return "", err
	}
	return p.Path, p.Install()
}

func PlanInstall(m remote.Machine, helpersDir string) (Plan, error) {
	running, err := inspect(runningProgram)
	if err != nil {
		return Plan{}, err
	}
	dir := remote.Quote(helpersDir)
	answer, err := m.Run("uname -sm; touch -c "+dir+"/"+running.name+" 2>/dev/null; ls -1 "+dir+" 2>/dev/null || true", nil)
	if err != nil {
		return Plan{}, err
	}
	lines := strings.Split(strings.TrimSpace(answer), "\n")
	p := Plan{Machine: m, System: lines[0]}
	system := strings.Fields(lines[0])
	if len(system) != 2 || system[0] != "Linux" {
		return p, &UnsupportedError{fmt.Sprintf("the Machine %s runs %q, and ibx only runs on Linux", m.Name, lines[0])}
	}
	arch, ok := architectures[system[1]]
	if !ok {
		return p, &UnsupportedError{fmt.Sprintf("the Machine %s has a %s processor, and ibx has no helper for it", m.Name, system[1])}
	}
	chosen, err := helperFor(running, arch)
	if err != nil {
		return p, &UnsupportedError{err.Error()}
	}
	p.Binary, p.Size = chosen.path, chosen.size
	p.Path = path.Join(helpersDir, chosen.name)
	p.Present = slices.Contains(lines[1:], chosen.name)
	return p, nil
}

func (p Plan) Install() error {
	if p.Present {
		return nil
	}
	f, err := os.Open(p.Binary)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if name, err := nameOf(f); err != nil {
		return err
	} else if name != path.Base(p.Path) {
		return errors.New("an update replaced ibx's files while it was copying the helper; run the command again")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	partial := remote.Quote(p.Path + partialMark + randomID())
	script := fmt.Sprintf("mkdir -p %s && cat > %s && test \"$(wc -c < %[2]s)\" -eq %d && chmod 755 %[2]s && mv -f %[2]s %[4]s || { rm -f %[2]s; exit 1; }",
		remote.Quote(path.Dir(p.Path)), partial, p.Size, remote.Quote(p.Path))
	if _, err := p.Machine.Run(script, f); err != nil {
		return fmt.Errorf("copying the helper: %w", err)
	}
	return nil
}

type program struct {
	path   string
	name   string
	source string
	size   int64
}

func inspect(path string) (program, error) {
	f, err := os.Open(path)
	if err != nil {
		return program{}, err
	}
	defer func() { _ = f.Close() }()
	info, err := buildinfo.Read(f)
	if err != nil {
		return program{}, err
	}
	stat, err := f.Stat()
	if err != nil {
		return program{}, err
	}
	name, err := nameOf(f)
	return program{path: path, name: name, source: source(info), size: stat.Size()}, err
}

func helperFor(running program, arch string) (program, error) {
	if arch == runtime.GOARCH {
		return running, nil
	}
	self, err := os.Executable()
	if err != nil {
		return program{}, err
	}
	return besideFor(running, self, arch)
}

func besideFor(running program, self, arch string) (program, error) {
	beside := filepath.Join(filepath.Dir(self), "ibx-linux-"+arch)
	for _, path := range []string{beside, beside + dirs.PreviousBuild} {
		if candidate, err := inspect(path); err == nil && candidate.source == running.source {
			return candidate, nil
		}
	}
	return program{}, fmt.Errorf("the Machine needs the %s helper, and there is no %s from the same build as %s", arch, beside, self)
}

func source(info *debug.BuildInfo) string {
	var revision, modified string
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			modified = s.Value
		}
	}
	return revision + " " + modified
}

func nameOf(program io.Reader) (string, error) {
	sum := sha256.New()
	if _, err := io.Copy(sum, program); err != nil {
		return "", err
	}
	return "ibx-" + hex.EncodeToString(sum.Sum(nil))[:16], nil
}

func randomID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
