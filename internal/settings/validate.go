package settings

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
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

var (
	operatingSystems = []string{"linux"}
	processorTypes   = []string{"amd64", "arm64"}
	secretName       = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

func (s Settings) validate() error {
	if err := oneOf("os", s.OS, operatingSystems); err != nil {
		return err
	}
	if err := oneOf("arch", s.Arch, processorTypes); err != nil {
		return err
	}
	for _, folder := range s.Returned {
		if folder == "" || path.IsAbs(folder) || path.Clean(folder) == ".." || strings.HasPrefix(path.Clean(folder), "../") {
			return fmt.Errorf("returned folder %q must be a path inside the Checkout", folder)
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
