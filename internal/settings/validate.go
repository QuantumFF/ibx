package settings

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Memory uint64

var memoryUnits = map[string]uint64{"": 1, "K": 1 << 10, "M": 1 << 20, "G": 1 << 30, "T": 1 << 40}

func (m *Memory) UnmarshalText(text []byte) error {
	s := strings.TrimSpace(string(text))
	digits := strings.TrimRight(s, "KMGTiB")
	unit := strings.TrimSuffix(strings.TrimSuffix(s[len(digits):], "B"), "i")
	scale, ok := memoryUnits[unit]
	n, err := strconv.ParseUint(digits, 10, 64)
	if !ok || err != nil || n == 0 {
		return fmt.Errorf("memory %q is not an amount such as \"512M\" or \"4G\"", s)
	}
	*m = Memory(n * scale)
	return nil
}

const defaultWaitLimit = 2 * time.Minute

type WaitLimit time.Duration

func (d *WaitLimit) UnmarshalText(text []byte) error {
	s := strings.TrimSpace(string(text))
	parsed, err := time.ParseDuration(s)
	if err != nil || parsed <= 0 {
		return fmt.Errorf("wait_limit %q is not a length of time such as \"90s\" or \"5m\"", s)
	}
	*d = WaitLimit(parsed)
	return nil
}

func (d WaitLimit) MarshalText() ([]byte, error) {
	return []byte(time.Duration(d).String()), nil
}

func (s Settings) Wait() time.Duration {
	if s.WaitLimit == 0 {
		return defaultWaitLimit
	}
	return time.Duration(s.WaitLimit)
}

var (
	operatingSystems = []string{"linux"}
	processorTypes   = []string{"amd64", "arm64"}
	secretName       = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	SharedScriptName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
)

func insideCheckout(p string) bool {
	clean := path.Clean(p)
	return p != "" && !path.IsAbs(p) && clean != ".." && !strings.HasPrefix(clean, "../")
}

func (s Settings) validate() error {
	if err := oneOf("os", s.OS, operatingSystems); err != nil {
		return err
	}
	if err := oneOf("arch", s.Arch, processorTypes); err != nil {
		return err
	}
	for _, folder := range s.Returned {
		if !insideCheckout(folder) {
			return fmt.Errorf("returned folder %q must be a path inside the Checkout", folder)
		}
	}
	for _, file := range s.Setup.ReplayOn {
		if !insideCheckout(file) {
			return fmt.Errorf("setup.replay_on: %q must be a path inside the Checkout", file)
		}
	}
	for _, name := range s.Setup.Shared {
		if !SharedScriptName.MatchString(name) {
			return fmt.Errorf("setup.shared: %q is not a shared Setup Script name; use letters, digits, - and _", name)
		}
	}
	if err := patterns("withheld", s.Withheld); err != nil {
		return err
	}
	for name, c := range s.Commands {
		if strings.TrimSpace(name) == "" {
			return errors.New("a command under [commands] has an empty name")
		}
		if err := patterns(fmt.Sprintf("commands.%q.withheld", name), c.Withheld); err != nil {
			return err
		}
		for _, secret := range c.Secrets {
			if !secretName.MatchString(secret) {
				return fmt.Errorf("commands.%q.secrets: %q is not a valid environment variable name", name, secret)
			}
		}
	}
	return nil
}

func oneOf(key, value string, allowed []string) error {
	if value == "" {
		return nil
	}
	for _, a := range allowed {
		if value == a {
			return nil
		}
	}
	return fmt.Errorf("%s %q is not one of %s", key, value, strings.Join(allowed, ", "))
}

func patterns(key string, list []string) error {
	for _, p := range list {
		if _, err := path.Match(p, ""); p == "" || err != nil {
			return fmt.Errorf("%s: %q is not a valid file pattern", key, p)
		}
	}
	return nil
}
