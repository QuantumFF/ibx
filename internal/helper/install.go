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

func Install(m remote.Machine, helpersDir string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	own, err := fileName(self)
	if err != nil {
		return "", err
	}
	dir := remote.Quote(helpersDir)
	answer, err := m.Run("uname -sm; touch -c "+dir+"/"+own+" 2>/dev/null; ls -1 "+dir+" 2>/dev/null || true", nil)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(answer), "\n")
	system := strings.Fields(lines[0])
	if len(system) != 2 || system[0] != "Linux" {
		return "", fmt.Errorf("the Machine %s runs %q, and ibx only runs on Linux", m.Name, lines[0])
	}
	arch, ok := architectures[system[1]]
	if !ok {
		return "", fmt.Errorf("the Machine %s has a %s processor, and ibx has no helper for it", m.Name, system[1])
	}
	binary, err := binaryFor(self, arch)
	if err != nil {
		return "", err
	}
	name := own
	if binary != self {
		if name, err = fileName(binary); err != nil {
			return "", err
		}
	}
	installed := path.Join(helpersDir, name)
	if slices.Contains(lines[1:], name) {
		return installed, nil
	}
	f, err := os.Open(binary)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	partial := remote.Quote(installed + partialMark + randomID())
	script := fmt.Sprintf("mkdir -p %s && cat > %s && test \"$(wc -c < %[2]s)\" -eq %d && chmod 755 %[2]s && mv -f %[2]s %[4]s || { rm -f %[2]s; exit 1; }",
		dir, partial, info.Size(), remote.Quote(installed))
	if _, err := m.Run(script, f); err != nil {
		return "", fmt.Errorf("copying the helper: %w", err)
	}
	return installed, nil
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
