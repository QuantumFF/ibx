package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const recordFile = "update.json"

type record struct {
	Checked          time.Time `json:"checked,omitzero"`
	Problem          string    `json:"problem,omitempty"`
	Updated          time.Time `json:"updated,omitzero"`
	Previous         string    `json:"previous,omitempty"`
	Skipped          string    `json:"skipped,omitempty"`
	Unsigned         bool      `json:"unsigned,omitempty"`
	PreviousUnsigned bool      `json:"previous_unsigned,omitempty"`
}

func (u Updater) lock() (func(), error) {
	folder, err := os.Open(filepath.Dir(u.program))
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(folder.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = folder.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New("another update of ibx is under way")
		}
		return nil, err
	}
	return func() { _ = folder.Close() }, nil
}

func (u Updater) load() (record, error) {
	path := filepath.Join(u.state, recordFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return record{}, nil
	}
	if err != nil {
		return record{}, err
	}
	var r record
	if err := json.Unmarshal(data, &r); err != nil {
		return record{}, fmt.Errorf("reading %s: %w", path, err)
	}
	return r, nil
}

func (u Updater) save(r record) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(u.state, 0o700); err != nil {
		return err
	}
	path := filepath.Join(u.state, recordFile)
	partial := path + ".partial"
	if err := os.WriteFile(partial, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(partial, path)
}
