package launcher

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed icon.svg
var icon []byte

type Launcher struct {
	Entry string
	Name  string
}

func (l Launcher) Icon() string {
	return strings.TrimSuffix(l.Entry, ".desktop") + ".svg"
}

func (l Launcher) Install(program string, args ...string) error {
	if !filepath.IsAbs(l.Entry) {
		return errors.New("ibx can't tell where app launchers live: set HOME or XDG_DATA_HOME")
	}
	line, err := execLine(append([]string{program}, args...))
	if err != nil {
		return err
	}
	if strings.ContainsFunc(l.Icon(), isControl) {
		return fmt.Errorf("ibx can't name the icon %q in a launcher, since it holds a control character", l.Icon())
	}
	entry := strings.Join([]string{
		"[Desktop Entry]",
		"Type=Application",
		"Version=1.5",
		"Name=" + escapeString(l.Name),
		"Comment=See the load on every Machine and the Runs on them",
		"Exec=" + escapeString(line),
		"Icon=" + escapeString(l.Icon()),
		"Terminal=false",
		"Categories=Development;",
		"",
	}, "\n")
	if err := os.MkdirAll(filepath.Dir(l.Entry), 0o755); err != nil {
		return err
	}
	if err := writeFile(l.Icon(), icon); err != nil {
		return err
	}
	return writeFile(l.Entry, []byte(entry))
}

func (l Launcher) Remove() error {
	var errs []error
	for _, path := range []string{l.Entry, l.Icon()} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func writeFile(path string, content []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temporary.Name()) }()
	if _, err := temporary.Write(content); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Chmod(0o644); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}

func execLine(args []string) (string, error) {
	quoted := make([]string, len(args))
	for i, arg := range args {
		if strings.ContainsFunc(arg, isControl) {
			return "", fmt.Errorf("ibx can't start %q from a launcher, since it holds a control character", arg)
		}
		quoted[i] = quoteArg(arg)
	}
	return strings.Join(quoted, " "), nil
}

func quoteArg(arg string) string {
	arg = strings.ReplaceAll(arg, "%", "%%")
	if arg != "" && !strings.ContainsAny(arg, " \"'\\><~|&;$*?#()`") {
		return arg
	}
	return `"` + strings.NewReplacer(`"`, `\"`, "`", "\\`", `$`, `\$`, `\`, `\\`).Replace(arg) + `"`
}

func escapeString(value string) string {
	return strings.ReplaceAll(value, `\`, `\\`)
}

func isControl(r rune) bool {
	return r < 0x20 || r == 0x7f
}
