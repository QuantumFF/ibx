package runlog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
	Session  string    `json:"session,omitempty"`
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
	Run      string
	Project  string
	Command  string
	Search   string
	Kind     Kind
	Checkout string
	Machine  string
	ExitCode *int
	Failed   bool
	Since    time.Time
	Until    time.Time
	Limit    int
}

const WhenForms = "a duration ago such as 2h, a date such as 2026-12-18, or a time such as 2026-12-18T14:00"

func ParseWhen(text string, now time.Time) (time.Time, error) {
	if text == "" {
		return time.Time{}, nil
	}
	if d, err := time.ParseDuration(text); err == nil {
		return now.Add(-d), nil
	}
	if t, err := time.Parse(time.RFC3339, text); err == nil {
		return t, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, text, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q is not a time; give %s", text, WhenForms)
}

const failed = "failed"

func (f *Filter) SetExit(text string) error {
	f.ExitCode, f.Failed = nil, false
	switch text {
	case "":
		return nil
	case failed:
		f.Failed = true
		return nil
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		return fmt.Errorf("%q is not an exit code; give a number or %q", text, failed)
	}
	f.ExitCode = &n
	return nil
}

func (e Entry) Failed() bool {
	return e.Error != "" || e.ExitCode == nil || *e.ExitCode != 0
}

func (f Filter) Matches(e Entry) bool {
	switch {
	case f.Run != "" && e.Run != f.Run:
		return false
	case f.Project != "" && e.Project != f.Project:
		return false
	case f.Command != "" && e.Command != f.Command:
		return false
	case f.Kind != "" && e.Kind != f.Kind:
		return false
	case f.Checkout != "" && e.Checkout != f.Checkout:
		return false
	case f.Search != "" && !strings.Contains(e.Command, f.Search):
		return false
	case f.Machine != "" && e.Machine != f.Machine:
		return false
	case f.ExitCode != nil && (e.ExitCode == nil || *e.ExitCode != *f.ExitCode):
		return false
	case f.Failed && !e.Failed():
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
	kind := []byte(`"kind":"` + string(f.Kind) + `"`)
	for scanner.Scan() {
		if f.Command != "" && !bytes.Contains(scanner.Bytes(), quoted) {
			continue
		}
		if f.Kind != "" && !bytes.Contains(scanner.Bytes(), kind) {
			continue
		}
		var e Entry
		if json.Unmarshal(scanner.Bytes(), &e) != nil {
			continue
		}
		if f.Matches(e) {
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
