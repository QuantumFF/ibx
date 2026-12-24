package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/systemd"
)

const (
	releasePort     = 7430
	developmentPort = 7431
	settingsFile    = "dashboard.json"
	lockFile        = "dashboard.lock"
	wantedBy        = "default.target"
	startLimit      = 15 * time.Second
	lockPatience    = 2 * time.Second
	pause           = 50 * time.Millisecond
)

type Service struct {
	program string
	host    string
	port    int
	dirs    dirs.Dirs
}

type settings struct {
	Port    int    `json:"port"`
	Tailnet string `json:"tailnet,omitempty"`
}

func New(version string, d dirs.Dirs) (Service, error) {
	program, err := os.Executable()
	if err != nil {
		return Service{}, err
	}
	port := releasePort
	if version == dirs.DevelopmentVersion {
		port = developmentPort
	}
	return Service{program: program, host: d.Keyring + ".localhost", port: port, dirs: d}, nil
}

func (s Service) load() (settings, error) {
	path := filepath.Join(s.dirs.Config, settingsFile)
	found := settings{Port: s.port}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return found, nil
	}
	if err != nil {
		return settings{}, err
	}
	if err := json.Unmarshal(data, &found); err != nil {
		return settings{}, fmt.Errorf("reading %s: %w", path, err)
	}
	return found, nil
}

func (s Service) save(chosen settings) error {
	data, err := json.MarshalIndent(chosen, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dirs.Config, 0o700); err != nil {
		return err
	}
	path := filepath.Join(s.dirs.Config, settingsFile)
	partial := path + ".partial"
	if err := os.WriteFile(partial, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(partial, path)
}

func (s Service) Port() (int, error) {
	chosen, err := s.load()
	return chosen.Port, err
}

func (s Service) Host() string {
	return s.host
}

func (s Service) Tailnet() (string, error) {
	chosen, err := s.load()
	return chosen.tailnetAuthority(), err
}

func (c settings) tailnetAuthority() string {
	if c.Tailnet == "" {
		return ""
	}
	return c.Tailnet + ":" + strconv.Itoa(c.Port)
}

func (s Service) local(port int) string {
	return "http://" + s.host + ":" + strconv.Itoa(port)
}

func (s Service) Addresses() (local, tailnet string, err error) {
	chosen, err := s.load()
	if err != nil {
		return "", "", err
	}
	if authority := chosen.tailnetAuthority(); authority != "" {
		tailnet = "https://" + authority
	}
	return s.local(chosen.Port), tailnet, nil
}

func (s Service) Install(port int) (string, error) {
	chosen, err := s.load()
	if err != nil {
		return "", err
	}
	before := chosen
	if port != 0 && port != chosen.Port {
		if chosen.Tailnet != "" {
			return "", errors.New("devices on your tailnet reach the dashboard on its current port. Run `ibx service tailscale off` before you change it")
		}
		chosen.Port = port
	}
	if s.dirs.Units == "" {
		return "", errors.New("ibx can't tell where systemd's user units live: set HOME or XDG_CONFIG_HOME")
	}
	unit, err := s.unit()
	if err != nil {
		return "", err
	}
	was := s.installed()
	if err := os.MkdirAll(s.dirs.Units, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(s.unitPath(), []byte(unit), 0o644); err != nil {
		return "", err
	}
	if err := s.save(chosen); err != nil {
		return "", err
	}
	err = control([]string{"daemon-reload"}, []string{"enable", s.dirs.Service}, []string{"restart", s.dirs.Service})
	reached := err == nil
	if reached && !s.startsWithin(startLimit) {
		err = fmt.Errorf("the dashboard didn't start on port %d. `systemctl --user status %s` says why; when another program has the port, choose one with `ibx service install --port PORT`", chosen.Port, s.dirs.Service)
	}
	switch {
	case err != nil && was && before != chosen:
		return "", errors.Join(err, s.goBackTo(before))
	case err != nil && !was && !reached:
		return "", errors.Join(err, s.removeUnit())
	case err != nil:
		return "", err
	}
	said := fmt.Sprintf("The dashboard now runs all the time, at %s.\nPair a browser with `ibx pair`, or with `ibx dashboard` for one on this computer.", s.local(chosen.Port))
	if !lingers() {
		said += "\nIt stops when you log out. To keep it running, run `loginctl enable-linger`."
	}
	return said, nil
}

func (s Service) goBackTo(before settings) error {
	if err := s.save(before); err != nil {
		return err
	}
	if err := control([]string{"restart", s.dirs.Service}); err != nil {
		return err
	}
	if !s.startsWithin(startLimit) {
		return fmt.Errorf("it doesn't run on port %d either", before.Port)
	}
	return fmt.Errorf("it stays on port %d", before.Port)
}

func (s Service) unit() (string, error) {
	program, err := systemd.Quote(s.program)
	if err != nil {
		return "", err
	}
	var environment strings.Builder
	for _, kv := range []string{
		"PATH=" + os.Getenv("PATH"),
		"IBX_CONFIG_DIR=" + s.dirs.Config,
		"IBX_STATE_DIR=" + s.dirs.State,
		"IBX_MIRROR_DIR=" + s.dirs.Mirrors,
	} {
		quoted, err := systemd.Quote(kv)
		if err != nil {
			return "", err
		}
		environment.WriteString("Environment=" + quoted + "\n")
	}
	return `[Unit]
Description=ibx dashboard
StartLimitIntervalSec=0

[Service]
` + environment.String() + "ExecStart=" + program + ` service run
Restart=always
RestartSec=2
KillMode=process

[Install]
WantedBy=` + wantedBy + "\n", nil
}

func (s Service) Remove() (string, error) {
	if s.installed() {
		if err := control([]string{"disable", "--now", s.dirs.Service}); err != nil {
			return "", err
		}
	}
	if err := s.removeUnit(); err != nil {
		return "", err
	}
	said := "The dashboard no longer runs. Its Paired Devices stay paired for when you install it again."
	if tailnet, err := s.Tailnet(); err != nil || tailnet == "" {
		return said, err
	}
	off, err := s.TailscaleOff()
	return said + "\n" + off, err
}

func (s Service) unitPath() string {
	return filepath.Join(s.dirs.Units, s.dirs.Service)
}

func (s Service) installed() bool {
	_, err := os.Stat(s.unitPath())
	return err == nil
}

func (s Service) removeUnit() error {
	var errs []error
	for _, path := range []string{filepath.Join(s.dirs.Units, wantedBy+".wants", s.dirs.Service), s.unitPath()} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func control(commands ...[]string) error {
	for _, args := range commands {
		err := systemd.Control(args...)
		if errors.Is(err, systemd.ErrMissing) {
			return errors.New("ibx keeps the dashboard running with systemd, and there is no systemctl on PATH. Start `ibx service run` some other way")
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func lingers() bool {
	out, err := exec.Command("loginctl", "show-user", strconv.Itoa(os.Getuid()), "--property=Linger", "--value").Output()
	return err == nil && strings.TrimSpace(string(out)) == "yes"
}

type Status struct {
	Installed bool
	Running   bool
	Local     string
	Tailnet   string
}

func (s Service) Status() (Status, error) {
	local, tailnet, err := s.Addresses()
	return Status{Installed: s.installed(), Running: s.Running(), Local: local, Tailnet: tailnet}, err
}

func (s Service) Hold() (func(), error) {
	if err := os.MkdirAll(s.dirs.State, 0o700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(s.dirs.State, lockFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for end := time.Now().Add(lockPatience); ; time.Sleep(pause) {
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { _ = lock.Close() }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) || time.Now().After(end) {
			_ = lock.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) {
				err = errors.New("the dashboard already runs")
			}
			return nil, err
		}
	}
}

func (s Service) Running() bool {
	lock, err := os.Open(filepath.Join(s.dirs.State, lockFile))
	if err != nil {
		return false
	}
	defer func() { _ = lock.Close() }()
	return errors.Is(syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB), syscall.EWOULDBLOCK)
}

func (s Service) startsWithin(limit time.Duration) bool {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(pause) {
		if s.Running() {
			return true
		}
	}
	return false
}

func (s Service) Replaced() bool {
	running, err := os.Stat("/proc/self/exe")
	if err != nil {
		return false
	}
	installed, err := os.Stat(s.program)
	return err == nil && !os.SameFile(running, installed)
}
