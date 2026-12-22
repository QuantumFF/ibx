package project

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var ErrNotACheckout = errors.New("not inside a git repository")

type Checkout struct {
	Root      string
	Subfolder string
	ProjectID string
	GitDir    string
	CommonDir string
}

func Find(dir string) (Checkout, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return Checkout{}, err
	}
	cmd := exec.Command("git", "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir", "--absolute-git-dir")
	cmd.Dir = real
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return Checkout{}, fmt.Errorf("%s: %w", dir, ErrNotACheckout)
		}
		return Checkout{}, fmt.Errorf("git rev-parse: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 3 {
		return Checkout{}, fmt.Errorf("%s: %w", dir, ErrNotACheckout)
	}
	sub, err := filepath.Rel(lines[0], real)
	if err != nil || sub == ".." || strings.HasPrefix(sub, "../") {
		return Checkout{}, fmt.Errorf("%s: %w", dir, ErrNotACheckout)
	}
	common := filepath.Clean(lines[1])
	return Checkout{
		Root:      lines[0],
		Subfolder: filepath.ToSlash(sub),
		ProjectID: id(common),
		GitDir:    filepath.Clean(lines[2]),
		CommonDir: common,
	}, nil
}

func id(commonDir string) string {
	name := filepath.Base(commonDir)
	if name == ".git" {
		name = filepath.Base(filepath.Dir(commonDir))
	}
	name = strings.TrimSuffix(name, ".git")
	sum := sha256.Sum256([]byte(commonDir))
	return name + "-" + hex.EncodeToString(sum[:])[:12]
}

var idSuffix = regexp.MustCompile("-[0-9a-f]{12}$")

func Name(id string) string {
	return idSuffix.ReplaceAllString(id, "")
}
