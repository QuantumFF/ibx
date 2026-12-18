package permission

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

const fileName = "permissions.json"

type Permission struct {
	Project string    `json:"project"`
	Machine string    `json:"machine"`
	Given   time.Time `json:"given"`
}

type Store struct {
	path string
}

func Open(stateDir string) Store {
	return Store{path: filepath.Join(stateDir, fileName)}
}

func (s Store) Allowed(project, machine string) (bool, error) {
	list, err := s.List()
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(list, matching(project, machine)), nil
}

func (s Store) List() ([]Permission, error) {
	var list []Permission
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("%s is not valid: %w", s.path, err)
	}
	return list, nil
}

func (s Store) Allow(project, machine string, given time.Time) error {
	return s.update(func(list []Permission) []Permission {
		if slices.ContainsFunc(list, matching(project, machine)) {
			return list
		}
		return append(list, Permission{Project: project, Machine: machine, Given: given})
	})
}

func (s Store) Withdraw(project, machine string) error {
	return s.update(func(list []Permission) []Permission {
		return slices.DeleteFunc(list, matching(project, machine))
	})
}

func matching(project, machine string) func(Permission) bool {
	return func(p Permission) bool { return p.Project == project && p.Machine == machine }
}

func (s Store) update(change func([]Permission) []Permission) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(s.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("locking %s: %w", s.path, err)
	}
	list, err := s.List()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(change(list), "", "  ")
	if err != nil {
		return err
	}
	partial := s.path + ".partial"
	if err := os.WriteFile(partial, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(partial, s.path)
}

func (s Store) WithdrawMachine(machine string) error {
	return s.update(func(list []Permission) []Permission {
		return slices.DeleteFunc(list, func(p Permission) bool { return p.Machine == machine })
	})
}
