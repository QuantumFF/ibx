package checkoutsync

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

var ErrNotInRepository = errors.New("not inside a git repository")

type Checkout struct {
	Root      string
	Subfolder string
}

func Find(dir string) (Checkout, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return Checkout{}, err
	}
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = real
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return Checkout{}, ErrNotInRepository
	}
	if err != nil {
		return Checkout{}, fmt.Errorf("git rev-parse in %s: %w", real, err)
	}
	root := strings.TrimSuffix(string(out), "\n")
	sub, err := filepath.Rel(root, real)
	if err != nil || sub == ".." || strings.HasPrefix(sub, "../") {
		return Checkout{}, ErrNotInRepository
	}
	return Checkout{Root: root, Subfolder: filepath.ToSlash(sub)}, nil
}
