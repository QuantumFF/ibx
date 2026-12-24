package sudo

import (
	"crypto/sha256"
	"encoding/hex"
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

const (
	fileName    = "sudo.json"
	AllMachines = ""
)

type Approval struct {
	Command string    `json:"command"`
	Machine string    `json:"machine,omitempty"`
	Given   time.Time `json:"given"`
}

type Waiting struct {
	Command string    `json:"command"`
	Machine string    `json:"machine"`
	Script  string    `json:"script"`
	Project string    `json:"project,omitempty"`
	Since   time.Time `json:"since"`
}

func (w Waiting) ID() string {
	sum := sha256.Sum256([]byte(w.Machine + "\x00" + w.Command))
	return "sudo-" + hex.EncodeToString(sum[:])[:12]
}

type record struct {
	Approved []Approval `json:"approved"`
	Waiting  []Waiting  `json:"waiting"`
}

type Store struct {
	path string
}

func Open(stateDir string) Store {
	return Store{path: filepath.Join(stateDir, fileName)}
}

func (r record) approved(machine, command string) bool {
	return slices.ContainsFunc(r.Approved, func(a Approval) bool {
		return a.Command == command && (a.Machine == AllMachines || a.Machine == machine)
	})
}

func (s Store) Approved(machine, command string) (bool, error) {
	r, err := s.read()
	return err == nil && r.approved(machine, command), err
}

func (s Store) Wait(machine, project string, script Script, now time.Time) ([]Waiting, error) {
	var waiting []Waiting
	err := s.update(func(r *record) {
		for _, c := range script.Commands {
			if r.approved(machine, c) {
				continue
			}
			w := Waiting{Command: c, Machine: machine, Script: script.Name, Project: project, Since: now}
			waiting = append(waiting, w)
			if !slices.ContainsFunc(r.Waiting, func(o Waiting) bool { return o.ID() == w.ID() }) {
				r.Waiting = append(r.Waiting, w)
			}
		}
	})
	return waiting, err
}

func (s Store) Waiting() ([]Waiting, error) {
	r, err := s.read()
	return r.Waiting, err
}

func (s Store) Approve(machine, command string, now time.Time) error {
	return s.update(func(r *record) {
		if !r.approved(machine, command) {
			r.Approved = append(r.Approved, Approval{Command: command, Machine: machine, Given: now})
		}
		r.Waiting = slices.DeleteFunc(r.Waiting, func(w Waiting) bool { return r.approved(w.Machine, w.Command) })
	})
}

func (s Store) read() (record, error) {
	var r record
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return r, fmt.Errorf("%s is not valid: %w", s.path, err)
	}
	return r, nil
}

func (s Store) update(change func(*record)) error {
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
	r, err := s.read()
	if err != nil {
		return err
	}
	change(&r)
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	partial := s.path + ".partial"
	if err := os.WriteFile(partial, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(partial, s.path)
}
