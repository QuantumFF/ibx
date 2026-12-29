package dashboard

import (
	"fmt"

	"github.com/QuantumFF/ibx/internal/answers"
	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/machine"
	"github.com/QuantumFF/ibx/internal/pool"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/settings"
	"github.com/QuantumFF/ibx/internal/sudo"
	"github.com/QuantumFF/ibx/internal/update"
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
	Approvals() ([]approval.Request, error)
	Approve(id, answer string) (approval.Request, error)
	AfterApproval(machine string) (sudo.Followup, error)
	KeepSudoPassword(machine, password string, save bool) (said string, worked bool, err error)
	Projects() ([]ProjectState, error)
	SaveSettings(checkout string, content []byte) (string, error)
	SetSecret(project, name, value string) (string, error)
	DeleteSecret(project, name string) (string, error)
	Allow(project, machine string) (string, error)
	Withdraw(project, machine string) (string, error)
	Updates() (update.Status, error)
	InstallUpdate() (string, error)
	RollBackUpdate() (string, error)
	SetAutomaticUpdates(on bool) (string, error)
}

func On(d dirs.Dirs, u update.Updater) Operations {
	return &sender{dirs: d, updater: u}
}

type sender struct {
	dirs    dirs.Dirs
	updater update.Updater

	reports  answers.Latest[helper.Report]
	settings answers.Latest[helper.Settings]
	outputs  answers.Latest[run.Output]
}

func (s *sender) Machines() ([]run.MachineStatus, error) {
	return run.Status(s.dirs, s.reports.Ask)
}

func (s *sender) Queue() ([]run.Queued, error) {
	return run.Queue(s.dirs, s.reports.Ask)
}

func (s *sender) MoveInQueue(id string, position int) error {
	return run.MoveInQueue(s.dirs, id, position)
}

func (s *sender) Log(f runlog.Filter) ([]runlog.Entry, error) {
	return runlog.Read(s.dirs.State, f)
}

func (s *sender) MachineSettings() ([]machine.Configured, error) {
	return machine.Overview(s.dirs, s.settings.Ask)
}

func (s *sender) ChangeMachine(name string, changes ...helper.SettingChange) (helper.Settings, error) {
	return machine.Settings(s.dirs, name, changes...)
}

func (s *sender) SuggestMachines() (machine.Suggestions, error) {
	return machine.Suggest(s.dirs)
}

func (s *sender) CheckMachine(name string) (machine.Report, error) {
	in, err := pool.Contains(s.dirs.Config, name)
	if err != nil {
		return machine.Report{}, err
	}
	if in {
		return machine.Report{}, fmt.Errorf("%s is already in the Pool", name)
	}
	return machine.Check(s.dirs, name)
}

func (s *sender) AddMachine(r machine.Report) (machine.TestResult, error) {
	return machine.Add(r)
}

func (s *sender) DeclineMachine(r machine.Report) {
	r.Decline()
}

func (s *sender) RemoveMachine(name string, forget bool) error {
	if forget {
		return machine.Forget(s.dirs, name)
	}
	return machine.Remove(s.dirs, name)
}

func (s *sender) Stop(id string) error {
	return run.Stop(s.dirs, id)
}

func (s *sender) Output(id string, tail int64) (run.Output, error) {
	if tail == 0 {
		return run.ReadOutput(s.dirs, answers.InFull, id, tail)
	}
	return run.ReadOutput(s.dirs, s.outputs.Ask, id, tail)
}

func (s *sender) pool() ([]remote.Machine, error) {
	return machine.Pool(s.dirs)
}

func (s *sender) Approvals() ([]approval.Request, error) {
	return approval.Waiting(sudo.WaitingApprovals(s.dirs.State, sudo.Keyring(s.dirs.Keyring), s.pool), settings.EveryWaitingApproval(s.dirs.State))
}

func (s *sender) Approve(id, answer string) (approval.Request, error) {
	requests, err := s.Approvals()
	if err != nil {
		return approval.Request{}, err
	}
	r, err := approval.Find(requests, id)
	if err != nil {
		return approval.Request{}, err
	}
	return r, approval.Give(r, answer)
}

func (s *sender) AfterApproval(name string) (sudo.Followup, error) {
	return sudo.AfterApproval(sudo.Keyring(s.dirs.Keyring), s.pool, name)
}

func (s *sender) KeepSudoPassword(name, password string, save bool) (string, bool, error) {
	return sudo.KeepPassword(sudo.Keyring(s.dirs.Keyring), s.pool, name, password, save)
}

func (s *sender) Updates() (update.Status, error) {
	return s.updater.Status()
}

func (s *sender) InstallUpdate() (string, error) {
	return s.updater.Install()
}

func (s *sender) RollBackUpdate() (string, error) {
	return s.updater.RollBack()
}

func (s *sender) SetAutomaticUpdates(on bool) (string, error) {
	return s.updater.SetAutomatic(on)
}
