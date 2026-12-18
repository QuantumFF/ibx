package helper

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"
)

const (
	defaultUnattendedLimit = 5 * time.Minute
	settingsFile           = "settings.toml"
	SettingsLockFile       = "settings.lock"
	StartLockFile          = "start.lock"
	noLimit                = "none"
)

type Settings struct {
	Paused          bool          `toml:"paused" json:"paused"`
	RunLimit        int           `toml:"run_limit" json:"run_limit"`
	UnattendedLimit time.Duration `toml:"unattended_limit" json:"unattended_limit"`
}

type SettingChange struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type SettingValue struct {
	Name  string
	Value string
}

var durationType = reflect.TypeFor[time.Duration]()

func defaultSettings() Settings {
	return Settings{UnattendedLimit: defaultUnattendedLimit}
}

func (s Settings) check() error {
	switch {
	case s.RunLimit < 0:
		return errors.New("run_limit must be a whole number of Runs, or none")
	case s.UnattendedLimit <= 0:
		return errors.New("unattended_limit must be more than 0")
	}
	return nil
}

func (s Settings) Values() []SettingValue {
	v := reflect.ValueOf(s)
	values := make([]SettingValue, v.NumField())
	for i := range values {
		values[i] = SettingValue{Name: settingName(v.Type().Field(i)), Value: formatSetting(v.Field(i))}
	}
	return values
}

func SettingNames() []string {
	t := reflect.TypeFor[Settings]()
	names := make([]string, t.NumField())
	for i := range names {
		names[i] = settingName(t.Field(i))
	}
	return names
}

func settingName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("toml"), ",")
	return name
}

func (s *Settings) field(name string) (reflect.Value, error) {
	v := reflect.ValueOf(s).Elem()
	for i := range v.NumField() {
		if settingName(v.Type().Field(i)) == name {
			return v.Field(i), nil
		}
	}
	return reflect.Value{}, fmt.Errorf("a Machine has no setting %q; its settings are %s", name, strings.Join(SettingNames(), ", "))
}

func (s *Settings) set(change SettingChange) (any, error) {
	f, err := s.field(change.Name)
	if err != nil {
		return nil, err
	}
	value := strings.TrimSpace(change.Value)
	switch {
	case f.Type() == durationType:
		d, err := time.ParseDuration(value)
		if err != nil {
			return nil, fmt.Errorf("%s takes a time such as 5m or 1h30m, not %q", change.Name, change.Value)
		}
		f.SetInt(int64(d))
		return d.String(), nil
	case f.Kind() == reflect.Bool:
		b, err := strconv.ParseBool(value)
		if err != nil {
			return nil, fmt.Errorf("%s takes true or false, not %q", change.Name, change.Value)
		}
		f.SetBool(b)
		return b, nil
	case f.Kind() == reflect.Int:
		if value == noLimit {
			value = "0"
		}
		n, err := strconv.Atoi(value)
		if err != nil {
			return nil, fmt.Errorf("%s takes a whole number or %s, not %q", change.Name, noLimit, change.Value)
		}
		f.SetInt(int64(n))
		return n, nil
	}
	return nil, fmt.Errorf("the helper can't change %s", change.Name)
}

func formatSetting(f reflect.Value) string {
	switch {
	case f.Type() == durationType:
		return time.Duration(f.Int()).String()
	case f.Kind() == reflect.Int && f.Int() == 0:
		return noLimit
	}
	return fmt.Sprint(f.Interface())
}

func loadMachineSettings(state string) (Settings, error) {
	s := defaultSettings()
	path := filepath.Join(state, settingsFile)
	if _, err := toml.DecodeFile(path, &s); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return s, fmt.Errorf("the Machine's settings in %s: %w", path, err)
	}
	if err := s.check(); err != nil {
		return s, fmt.Errorf("the Machine's settings in %s: %w", path, err)
	}
	return s, nil
}

func changeMachineSettings(state string, changes []SettingChange) (Settings, error) {
	if len(changes) == 0 {
		return loadMachineSettings(state)
	}
	if err := os.MkdirAll(state, 0o700); err != nil {
		return Settings{}, err
	}
	unlock, err := lockFile(filepath.Join(state, SettingsLockFile))
	if err != nil {
		return Settings{}, err
	}
	defer unlock()
	s, err := loadMachineSettings(state)
	if err != nil {
		return s, err
	}
	path := filepath.Join(state, settingsFile)
	stored := map[string]any{}
	if _, err := toml.DecodeFile(path, &stored); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return s, fmt.Errorf("the Machine's settings in %s: %w", path, err)
	}
	for _, change := range changes {
		value, err := s.set(change)
		if err != nil {
			return s, err
		}
		stored[change.Name] = value
	}
	if err := s.check(); err != nil {
		return s, err
	}
	return s, writeSettings(path, stored)
}

func writeSettings(path string, stored map[string]any) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), settingsFile+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := toml.NewEncoder(tmp).Encode(stored); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func lockFile(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}

func refuseNewRun(state, run string) error {
	refused, err := newRunRefusal(state, run)
	if err != nil {
		return err
	}
	if refused != "" {
		return errors.New(refused)
	}
	return nil
}

func newRunRefusal(state, run string) (string, error) {
	s, err := loadMachineSettings(state)
	if err != nil {
		return "", err
	}
	if s.Paused {
		return "this Machine is Paused, so it takes no new Runs; `ibx machine resume` lets it take them again", nil
	}
	if s.RunLimit == 0 {
		return "", nil
	}
	going, err := goingExcept(state, run)
	if err != nil {
		return "", err
	}
	if going >= s.RunLimit {
		return fmt.Sprintf("this Machine has %s going, its limit of %s, so it takes no more until one ends", runCount(going), runCount(s.RunLimit)), nil
	}
	return "", nil
}

func runCount(n int) string {
	if n == 1 {
		return "1 Run"
	}
	return strconv.Itoa(n) + " Runs"
}
