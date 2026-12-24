package readings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const OverrideFile = "test-readings.json"

type values struct {
	Now      *time.Time `json:"now"`
	Disk     *Disk      `json:"disk"`
	Memory   *Memory    `json:"memory"`
	CPU      *CPU       `json:"cpu"`
	Load     *Load      `json:"load"`
	Power    *Power     `json:"power"`
	Programs *[]Program `json:"programs"`

	Details map[int]Detail `json:"details"`
}

type Override struct {
	real Source
	path string
}

func NewOverride(real Source, dir string) Override {
	return Override{real: real, path: filepath.Join(dir, OverrideFile)}
}

func (o Override) values() (values, error) {
	var v values
	data, err := os.ReadFile(o.path)
	if errors.Is(err, fs.ErrNotExist) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return v, fmt.Errorf("%s is not valid: %w", o.path, err)
	}
	return v, nil
}

func (o Override) Now() time.Time {
	if v, err := o.values(); err == nil && v.Now != nil {
		return *v.Now
	}
	return o.real.Now()
}

func (o Override) Disk(path string) (Disk, error) {
	return pick(o, func(v values) *Disk { return v.Disk }, func() (Disk, error) { return o.real.Disk(path) })
}

func (o Override) Memory() (Memory, error) {
	return pick(o, func(v values) *Memory { return v.Memory }, o.real.Memory)
}

func (o Override) CPU() (CPU, error) {
	return pick(o, func(v values) *CPU { return v.CPU }, o.real.CPU)
}

func (o Override) Load() (Load, error) {
	return pick(o, func(v values) *Load { return v.Load }, o.real.Load)
}

func (o Override) Power() (Power, error) {
	return pick(o, func(v values) *Power { return v.Power }, o.real.Power)
}

func (o Override) Programs() ([]Program, error) {
	return pick(o, func(v values) *[]Program { return v.Programs }, o.real.Programs)
}

func (o Override) Detail(pid int, variables ...string) Detail {
	if v, err := o.values(); err == nil && v.Programs != nil {
		return v.Details[pid]
	}
	return o.real.Detail(pid, variables...)
}

func pick[T any](o Override, field func(values) *T, real func() (T, error)) (T, error) {
	v, err := o.values()
	if err != nil {
		var zero T
		return zero, err
	}
	if given := field(v); given != nil {
		return *given, nil
	}
	return real()
}
