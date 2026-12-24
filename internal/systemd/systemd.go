package systemd

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

var ErrMissing = errors.New("there is no systemctl on PATH")

func Control(args ...string) error {
	out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if errors.Is(err, exec.ErrNotFound) {
		return ErrMissing
	}
	if err != nil {
		return fmt.Errorf("systemctl --user %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func Quote(value string) (string, error) {
	if strings.ContainsAny(value, "\"'\\$") || strings.ContainsFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "", fmt.Errorf("ibx can't write %q in a systemd unit, since it holds a quote, a backslash, a dollar sign or a control character", value)
	}
	return `"` + strings.ReplaceAll(value, "%", "%%") + `"`, nil
}
