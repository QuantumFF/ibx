package sandbox

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const folder = "sandbox-rules"

func Allow(stateDir, agent string) error {
	if err := os.MkdirAll(filepath.Join(stateDir, folder), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(stateDir, folder, agent), nil, 0o644)
}

func Withdraw(stateDir, agent string) error {
	err := os.Remove(filepath.Join(stateDir, folder, agent))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func Left(stateDir, agent string) (bool, error) {
	if agent == "" || filepath.Base(agent) != agent {
		return false, nil
	}
	_, err := os.Stat(filepath.Join(stateDir, folder, agent))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
