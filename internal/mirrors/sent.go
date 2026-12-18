package mirrors

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

const sentDir = "sent-mirrors"

type Sent struct {
	Checkout string `json:"checkout"`
	Mirror   string `json:"mirror"`
}

func Remember(stateDir, machine string, current Sent) (gone []string, err error) {
	err = updateSent(stateDir, machine, func(list []Sent) []Sent {
		if !slices.Contains(list, current) {
			list = append(list, current)
		}
		for _, s := range list {
			if _, err := os.Stat(s.Checkout); errors.Is(err, fs.ErrNotExist) {
				gone = append(gone, s.Mirror)
			}
		}
		return list
	})
	return gone, err
}

func Forget(stateDir, machine string, forgotten []string) error {
	if len(forgotten) == 0 {
		return nil
	}
	return updateSent(stateDir, machine, func(list []Sent) []Sent {
		return slices.DeleteFunc(list, func(s Sent) bool { return slices.Contains(forgotten, s.Mirror) })
	})
}

func updateSent(stateDir, machine string, change func([]Sent) []Sent) error {
	dir := filepath.Join(stateDir, sentDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, machine+".json")
	l, _, err := acquire(path+".lock", syscall.LOCK_EX)
	if err != nil {
		return err
	}
	defer l.release()
	var list []Sent
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	default:
		if err := json.Unmarshal(data, &list); err != nil {
			return fmt.Errorf("%s is not valid: %w", path, err)
		}
	}
	data, err = json.Marshal(change(list))
	if err != nil {
		return err
	}
	return writeAtomically(path, data)
}

func ForgetMachine(stateDir, machine string) error {
	path := filepath.Join(stateDir, sentDir, machine+".json")
	var problems []error
	for _, p := range []string{path, path + ".lock"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

func Remembered(stateDir, machine string, current Sent) (bool, error) {
	data, err := os.ReadFile(filepath.Join(stateDir, sentDir, machine+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var list []Sent
	if err := json.Unmarshal(data, &list); err != nil {
		return false, err
	}
	return slices.Contains(list, current), nil
}
