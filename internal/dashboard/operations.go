package dashboard

import (
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/runlog"
)

type Operations interface {
	Machines() ([]run.MachineStatus, error)
	Queue() ([]run.Queued, error)
	MoveInQueue(run string, position int) error
	Log(runlog.Filter) ([]runlog.Entry, error)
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
