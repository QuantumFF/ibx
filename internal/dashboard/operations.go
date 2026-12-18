package dashboard

import (
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/runlog"
)

type Operations interface {
	Machines() ([]run.MachineStatus, error)
	Queue() ([]run.Queued, error)
	Log(runlog.Filter) ([]runlog.Entry, error)
	Projects() ([]ProjectState, error)
	SaveSettings(checkout string, content []byte) (string, error)
	SetSecret(project, name, value string) (string, error)
	DeleteSecret(project, name string) (string, error)
	Allow(project, machine string) (string, error)
	Withdraw(project, machine string) (string, error)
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
