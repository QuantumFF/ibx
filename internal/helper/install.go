package helper

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/QuantumFF/ibx/internal/remote"
)

var architectures = map[string]string{
	"x86_64":  "amd64",
	"aarch64": "arm64",
	"arm64":   "arm64",
}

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
	self, err := os.Executable()
	if err != nil {
		return Plan{}, err
	}
	own, err := fileName(self)
	if err != nil {
		return Plan{}, err
	}
	dir := remote.Quote(helpersDir)
	answer, err := m.Run("uname -sm; touch -c "+dir+"/"+own+" 2>/dev/null; ls -1 "+dir+" 2>/dev/null || true", nil)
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
	if p.Binary, err = binaryFor(self, arch); err != nil {
		return p, &UnsupportedError{err.Error()}
	}
	name := own
	if p.Binary != self {
		if name, err = fileName(p.Binary); err != nil {
			return p, err
		}
	}
	info, err := os.Stat(p.Binary)
	if err != nil {
		return p, err
	}
	p.Size = info.Size()
	p.Path = path.Join(helpersDir, name)
	p.Present = slices.Contains(lines[1:], name)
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
	partial := remote.Quote(p.Path + partialMark + randomID())
	script := fmt.Sprintf("mkdir -p %s && cat > %s && test \"$(wc -c < %[2]s)\" -eq %d && chmod 755 %[2]s && mv -f %[2]s %[4]s || { rm -f %[2]s; exit 1; }",
		remote.Quote(path.Dir(p.Path)), partial, p.Size, remote.Quote(p.Path))
	if _, err := p.Machine.Run(script, f); err != nil {
		return fmt.Errorf("copying the helper: %w", err)
	}
	return nil
}

func binaryFor(self, arch string) (string, error) {
	if arch == runtime.GOARCH && runtime.GOOS == "linux" {
		return self, nil
	}
	sibling := filepath.Join(filepath.Dir(self), "ibx-linux-"+arch)
	if _, err := os.Stat(sibling); errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("the Machine needs the %s helper, and there is no %s beside %s", arch, sibling, self)
	} else if err != nil {
		return "", err
	}
	return sibling, nil
}

func fileName(binary string) (string, error) {
	f, err := os.Open(binary)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", err
	}
	return "ibx-" + hex.EncodeToString(sum.Sum(nil))[:16], nil
}

func randomID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
