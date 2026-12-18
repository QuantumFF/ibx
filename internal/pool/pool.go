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
	if err := CheckName(name); err != nil {
		return false, err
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

func Remove(configDir, name string) (removed bool, err error) {
	p, err := Load(configDir)
	if err != nil {
		return false, err
	}
	kept := slices.DeleteFunc(slices.Clone(p.Machines), func(m Machine) bool { return m.Name == name })
	if len(kept) == len(p.Machines) {
		return false, nil
	}
	p.Machines = kept
	return true, p.save(configDir)
}

func Contains(configDir, name string) (bool, error) {
	p, err := Load(configDir)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(p.Machines, func(m Machine) bool { return m.Name == name }), nil
}

func CheckName(name string) error {
	if !sshName.MatchString(name) {
		return fmt.Errorf("%q is not an SSH name; give the name you would pass to ssh, such as a Host from ~/.ssh/config", name)
	}
	return nil
}
