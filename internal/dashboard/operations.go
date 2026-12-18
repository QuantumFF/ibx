package dashboard

import (
	"fmt"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/machine"
	"github.com/QuantumFF/ibx/internal/pool"
	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/runlog"
)

type Operations interface {
	Machines() ([]run.MachineStatus, error)
	Queue() ([]run.Queued, error)
	MoveInQueue(run string, position int) error
	Log(runlog.Filter) ([]runlog.Entry, error)
	MachineSettings() ([]machine.Configured, error)
	ChangeMachine(name string, changes ...helper.SettingChange) (helper.Settings, error)
	SuggestMachines() (machine.Suggestions, error)
	CheckMachine(name string) (machine.Report, error)
	AddMachine(machine.Report) (machine.TestResult, error)
	DeclineMachine(machine.Report)
	RemoveMachine(name string, forget bool) error
	Stop(id string) error
	Output(id string, tail int64) (run.Output, error)
}

func On(d dirs.Dirs) Operations {
	return sender{dirs: d}
}

type sender struct {
	dirs dirs.Dirs
}

func (s sender) Machines() ([]run.MachineStatus, error) {
	return run.Status(s.dirs)
}

func (s sender) Queue() ([]run.Queued, error) {
	return run.Queue(s.dirs)
}

func (s sender) MoveInQueue(id string, position int) error {
	return run.MoveInQueue(s.dirs, id, position)
}

func (s sender) Log(f runlog.Filter) ([]runlog.Entry, error) {
	return runlog.Read(s.dirs.State, f)
}

func (s sender) MachineSettings() ([]machine.Configured, error) {
	return machine.Overview(s.dirs)
}

func (s sender) ChangeMachine(name string, changes ...helper.SettingChange) (helper.Settings, error) {
	return machine.Settings(s.dirs, name, changes...)
}

func (s sender) SuggestMachines() (machine.Suggestions, error) {
	return machine.Suggest(s.dirs)
}

func (s sender) CheckMachine(name string) (machine.Report, error) {
	in, err := pool.Contains(s.dirs.Config, name)
	if err != nil {
		return machine.Report{}, err
	}
	if in {
		return machine.Report{}, fmt.Errorf("%s is already in the Pool", name)
	}
	return machine.Check(s.dirs, name)
}

func (s sender) AddMachine(r machine.Report) (machine.TestResult, error) {
	return machine.Add(r)
}

func (s sender) DeclineMachine(r machine.Report) {
	r.Decline()
}

func (s sender) RemoveMachine(name string, forget bool) error {
	if forget {
		return machine.Forget(s.dirs, name)
	}
	return machine.Remove(s.dirs, name)
}

func (s sender) Stop(id string) error {
	return run.Stop(s.dirs, id)
}

func (s sender) Output(id string, tail int64) (run.Output, error) {
	return run.ReadOutput(s.dirs, id, tail)
}
