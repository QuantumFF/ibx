package silence

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

func file(state, machine string) string {
	return filepath.Join(state, "silent", machine)
}

func Remember(state, machine string) error {
	path := file(state, machine)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, nil, 0o600)
}

func Of(state, machine string) bool {
	_, err := os.Stat(file(state, machine))
	return err == nil
}

func ForgetMachine(state, machine string) error {
	if err := os.Remove(file(state, machine)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
