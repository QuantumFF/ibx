package stalls

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/QuantumFF/ibx/internal/readings"
)

const LeftOutFor = 5 * time.Minute

type Stall struct {
	At    time.Time `json:"at"`
	Error string    `json:"error"`
}

func (s Stall) Until() string {
	return s.end().Local().Format("15:04:05")
}

func (s Stall) end() time.Time {
	return s.At.Add(LeftOutFor)
}

func (s Stall) Why() string {
	return "a copy to it stalled, so ibx leaves it out until " + s.Until() + ": " + s.Error
}

func folder(state string) string {
	return filepath.Join(state, "stalls")
}

func file(state, machine string) string {
	return filepath.Join(folder(state), machine+".json")
}

func Remember(state, machine, cause string) error {
	data, err := json.Marshal(Stall{At: readings.ForMachine(state).Now(), Error: cause})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder(state), 0o700); err != nil {
		return err
	}
	partial, err := os.CreateTemp(folder(state), "*.partial")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(partial.Name()) }()
	if _, err := partial.Write(data); err != nil {
		_ = partial.Close()
		return err
	}
	if err := partial.Close(); err != nil {
		return err
	}
	return os.Rename(partial.Name(), file(state, machine))
}

func Current(state, machine string) (Stall, bool) {
	data, err := os.ReadFile(file(state, machine))
	if err != nil {
		return Stall{}, false
	}
	var s Stall
	if err := json.Unmarshal(data, &s); err != nil {
		return Stall{}, false
	}
	now := readings.ForMachine(state).Now()
	return s, !now.Before(s.At) && now.Before(s.end())
}

func ForgetMachine(state, machine string) error {
	if err := os.Remove(file(state, machine)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
