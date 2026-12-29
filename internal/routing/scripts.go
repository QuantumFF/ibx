package routing

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/QuantumFF/ibx/internal/project"
)

const longestScript = 256 << 10

func readScript(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > longestScript {
		return "", false
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()
	text, err := io.ReadAll(io.LimitReader(f, longestScript))
	return string(text), err == nil
}

func copiedFrom(c project.Checkout) func(string) bool {
	return func(path string) bool {
		folder, err := filepath.EvalSymlinks(filepath.Dir(path))
		if err != nil {
			return false
		}
		inside, err := filepath.Rel(c.Root, filepath.Join(folder, filepath.Base(path)))
		if err != nil || inside == ".." || strings.HasPrefix(inside, "../") {
			return false
		}
		ignored := exec.Command("git", "check-ignore", "--quiet", "--", inside)
		ignored.Dir = c.Root
		return ignored.Run() != nil
	}
}
