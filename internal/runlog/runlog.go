package runlog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const (
	fileName    = "runs.jsonl"
	oldFileName = "runs.1.jsonl"
	lockName    = "runs.lock"
	maxSize     = 8 << 20
)

type Kind string

const (
	KindRun   Kind = "run"
	KindLocal Kind = "local"
)

type Entry struct {
	Kind     Kind      `json:"kind"`
	Run      string    `json:"run,omitempty"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Command  string    `json:"command"`
	Checkout string    `json:"checkout,omitempty"`
	Project  string    `json:"project,omitempty"`
	Dir      string    `json:"dir"`
	Sender   string    `json:"sender"`
	Agent    string    `json:"agent,omitempty"`
	Machine  string    `json:"machine,omitempty"`
	Reason   string    `json:"reason,omitempty"`
	Rejoined bool      `json:"rejoined,omitempty"`
	Lost     bool      `json:"lost,omitempty"`
	Moved    bool      `json:"moved,omitempty"`
	Repeats  string    `json:"repeats,omitempty"`
	ExitCode *int      `json:"exit_code,omitempty"`
	Error    string    `json:"error,omitempty"`
	Timing   *Timing   `json:"timing,omitempty"`
	Memory   uint64    `json:"peak_memory,omitempty"`
}

type Timing struct {
	Connect Millis `json:"connect_ms"`
	Push    Millis `json:"push_ms"`
	Setup   Millis `json:"setup_ms,omitempty"`
	Queue   Millis `json:"queue_ms,omitempty"`
	Command Millis `json:"command_ms"`
	Return  Millis `json:"return_ms"`
}

type Millis float64

func Since(start time.Time) Millis {
	return Millis(time.Since(start).Round(100*time.Microsecond).Microseconds()) / 1000
}

func (e Entry) Duration() time.Duration {
	return e.End.Sub(e.Start)
}

type Filter struct {
	Project  string
	Command  string
	Kind     Kind
	Checkout string
	Since    time.Time
	Until    time.Time
	Limit    int
}

func (f Filter) matches(e Entry) bool {
	switch {
	case f.Project != "" && e.Project != f.Project:
		return false
	case f.Command != "" && e.Command != f.Command:
		return false
	case f.Kind != "" && e.Kind != f.Kind:
		return false
	case f.Checkout != "" && e.Checkout != f.Checkout:
		return false
	case !f.Since.IsZero() && e.Start.Before(f.Since):
		return false
	case !f.Until.IsZero() && !e.Start.Before(f.Until):
		return false
	}
	return true
}

func Append(stateDir string, e Entry) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	unlock, err := lock(stateDir, syscall.LOCK_EX)
	if err != nil {
		return err
	}
	defer unlock()
	path := filepath.Join(stateDir, fileName)
	if info, err := os.Stat(path); err == nil && info.Size() >= maxSize {
		if err := os.Rename(path, filepath.Join(stateDir, oldFileName)); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func Read(stateDir string, f Filter) ([]Entry, error) {
	if _, err := os.Stat(stateDir); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	unlock, err := lock(stateDir, syscall.LOCK_SH)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var entries []Entry
	for _, name := range []string{oldFileName, fileName} {
		if err := readFile(filepath.Join(stateDir, name), f, &entries); err != nil {
			return nil, err
		}
	}
	if f.Limit > 0 && len(entries) > f.Limit {
		entries = entries[len(entries)-f.Limit:]
	}
	return entries, nil
}

func readFile(path string, f Filter, entries *[]Entry) error {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, maxSize)
	quoted, err := json.Marshal(f.Command)
	if err != nil {
		return err
	}
	for scanner.Scan() {
		if f.Command != "" && !bytes.Contains(scanner.Bytes(), quoted) {
			continue
		}
		var e Entry
		if json.Unmarshal(scanner.Bytes(), &e) != nil {
			continue
		}
		if f.matches(e) {
			*entries = append(*entries, e)
		}
	}
	return scanner.Err()
}

func lock(stateDir string, how int) (func(), error) {
	f, err := os.OpenFile(filepath.Join(stateDir, lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}
