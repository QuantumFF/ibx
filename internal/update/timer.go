package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	serviceUnit = "ibx-update.service"
	timerUnit   = "ibx-update.timer"
	wantedTimer = "timers.target.wants/" + timerUnit
	timer       = `[Unit]
Description=Look for a newer build of ibx every 10 minutes

[Timer]
OnCalendar=*:0/10
RandomizedDelaySec=1min

[Install]
WantedBy=timers.target
`
)

func (u Updater) automatic() bool {
	_, err := os.Lstat(filepath.Join(u.units, wantedTimer))
	return err == nil && u.development() == nil
}

func (u Updater) SetAutomatic(on bool) (string, error) {
	if u.units == "" {
		return "", errors.New("ibx can't tell where systemd's user units live: set HOME or XDG_CONFIG_HOME")
	}
	if err := u.development(); err != nil {
		return "", err
	}
	if !on {
		return u.stopTimer()
	}
	if err := u.refusal(); err != nil {
		return "", err
	}
	program, err := quoteForUnit(u.program)
	if err != nil {
		return "", err
	}
	state, err := quoteForUnit("IBX_STATE_DIR=" + u.state)
	if err != nil {
		return "", err
	}
	was := u.automatic()
	service := "[Unit]\nDescription=Update ibx to its newest build\n\n[Service]\nType=oneshot\nEnvironment=" + state + "\nExecStart=" + program + " update scheduled\n"
	if err := os.MkdirAll(u.units, 0o755); err != nil {
		return "", err
	}
	for name, content := range map[string]string{serviceUnit: service, timerUnit: timer} {
		if err := os.WriteFile(filepath.Join(u.units, name), []byte(content), 0o644); err != nil {
			return "", err
		}
	}
	if err := errors.Join(systemctl("daemon-reload"), systemctl("enable", "--now", timerUnit)); err != nil {
		if !was {
			err = errors.Join(err, u.removeUnits())
		}
		return "", err
	}
	return "Automatic updates are on. ibx looks for a newer build every 10 minutes.", nil
}

func (u Updater) stopTimer() (string, error) {
	if u.automatic() {
		if err := systemctl("disable", "--now", timerUnit); err != nil {
			return "", err
		}
	}
	if err := u.removeUnits(); err != nil {
		return "", err
	}
	return "Automatic updates are off.", nil
}

func (u Updater) removeUnits() error {
	var errs []error
	for _, name := range []string{wantedTimer, timerUnit, serviceUnit} {
		if err := os.Remove(filepath.Join(u.units, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func systemctl(args ...string) error {
	out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New("automatic updates need systemd, and there is no systemctl on PATH. Run `ibx update` yourself, or from cron")
	}
	if err != nil {
		return fmt.Errorf("systemctl --user %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func quoteForUnit(value string) (string, error) {
	if strings.ContainsAny(value, "\"'\\$") || strings.ContainsFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "", fmt.Errorf("ibx can't write %q in a systemd unit, since it holds a quote, a backslash, a dollar sign or a control character", value)
	}
	return `"` + strings.ReplaceAll(value, "%", "%%") + `"`, nil
}
