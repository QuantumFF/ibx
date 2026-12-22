package helper

import (
	"runtime"

	"github.com/QuantumFF/ibx/internal/availability"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/readings"
)

type Report struct {
	OS       string                 `json:"os"`
	Arch     string                 `json:"arch"`
	Cores    int                    `json:"cores"`
	Load     float64                `json:"load"`
	Memory   readings.Memory        `json:"memory"`
	Runs     []RunInfo              `json:"runs"`
	Reserved int                    `json:"reserved"`
	Queue    []Waiting              `json:"queue,omitempty"`
	Settings Settings               `json:"settings"`
	Setups   map[string]SetupRecord `json:"setups,omitempty"`
	InUse    bool                   `json:"in_use"`
	Power    readings.Power         `json:"power"`
	Running  []string               `json:"running,omitempty"`

	Local []availability.LocalCommand `json:"local,omitempty"`

	Disk    readings.Disk    `json:"disk,omitzero"`
	Mirrors []mirrors.Listed `json:"mirrors,omitempty"`
}

func (r Report) Going() int {
	return unfinished(r.Runs) + r.Reserved
}

func unfinished(runs []RunInfo) int {
	going := 0
	for _, r := range runs {
		if !r.Finished {
			going++
		}
	}
	return going
}

func report(state string, setups []string) (Report, error) {
	source := readings.ForMachine(state)
	r := Report{OS: runtime.GOOS, Arch: runtime.GOARCH}
	cpu, err := source.CPU()
	if err != nil {
		return r, err
	}
	load, err := source.Load()
	if err != nil {
		return r, err
	}
	if r.Memory, err = source.Memory(); err != nil {
		return r, err
	}
	if r.Runs, err = listRuns(state); err != nil {
		return r, err
	}
	if r.Reserved, err = reservations(state, settingUp(r.Runs)...); err != nil {
		return r, err
	}
	if r.Queue, err = queue(state); err != nil {
		return r, err
	}
	if r.Settings, err = loadMachineSettings(state); err != nil {
		return r, err
	}
	if r.Setups, err = setupRecords(state, setups); err != nil {
		return r, err
	}
	a, err := readAvailability(state, r.Settings)
	if err != nil {
		return r, err
	}
	r.InUse, r.Power, r.Running, r.Local = a.InUse, a.Power, a.Running, a.Local
	r.Cores, r.Load = cpu.Cores, load.Average
	r.Mirrors, r.Disk, err = mirrors.NewStore(state, source).Storage(state)
	return r, err
}
