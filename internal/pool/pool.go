package pool

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

const fileName = "machines.json"

var sshName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@:%+-]*$`)

type Machine struct {
	Name string `json:"name"`
}

type Pool struct {
	Machines []Machine `json:"machines"`
}

func Load(configDir string) (Pool, error) {
	data, err := os.ReadFile(filepath.Join(configDir, fileName))
	if errors.Is(err, fs.ErrNotExist) {
		return Pool{}, nil
	}
	if err != nil {
		return Pool{}, err
	}
	var p Pool
	if err := json.Unmarshal(data, &p); err != nil {
		return Pool{}, fmt.Errorf("%s is not valid: %w", filepath.Join(configDir, fileName), err)
	}
	return p, nil
}

func Add(configDir, name string) (added bool, err error) {
	if !sshName.MatchString(name) {
		return false, fmt.Errorf("%q is not an SSH name; give the name you would pass to ssh, such as a Host from ~/.ssh/config", name)
	}
	p, err := Load(configDir)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(p.Machines, func(m Machine) bool { return m.Name == name }) {
		return false, nil
	}
	p.Machines = append(p.Machines, Machine{Name: name})
	return true, p.save(configDir)
}

func (p Pool) save(configDir string) error {
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(configDir, fileName+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(configDir, fileName))
}
