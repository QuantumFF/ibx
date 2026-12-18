package dashboard

import (
	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/machine"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/settings"
	"github.com/QuantumFF/ibx/internal/sudo"
)

type Operations interface {
	Machines() ([]run.MachineStatus, error)
	Queue() ([]run.Queued, error)
	Log(runlog.Filter) ([]runlog.Entry, error)
	Approvals() ([]approval.Request, error)
	Approve(id, answer string) (approval.Request, error)
	AfterApproval(machine string) (sudo.Followup, error)
	KeepSudoPassword(machine, password string, save bool) (said string, worked bool, err error)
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

func (s sender) Log(f runlog.Filter) ([]runlog.Entry, error) {
	return runlog.Read(s.dirs.State, f)
}

func (s sender) pool() ([]remote.Machine, error) {
	return machine.Pool(s.dirs)
}

func (s sender) Approvals() ([]approval.Request, error) {
	return approval.Waiting(sudo.WaitingApprovals(s.dirs.State, sudo.Keyring(s.dirs.Keyring), s.pool), settings.EveryWaitingApproval(s.dirs.State))
}

func (s sender) Approve(id, answer string) (approval.Request, error) {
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

func (s sender) AfterApproval(name string) (sudo.Followup, error) {
	return sudo.AfterApproval(sudo.Keyring(s.dirs.Keyring), s.pool, name)
}

func (s sender) KeepSudoPassword(name, password string, save bool) (string, bool, error) {
	return sudo.KeepPassword(sudo.Keyring(s.dirs.Keyring), s.pool, name, password, save)
}
