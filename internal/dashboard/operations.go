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

func (s sender) Log(f runlog.Filter) ([]runlog.Entry, error) {
	return runlog.Read(s.dirs.State, f)
}

func (s sender) Stop(id string) error {
	return run.Stop(s.dirs, id)
}

func (s sender) Output(id string, tail int64) (run.Output, error) {
	return run.ReadOutput(s.dirs, id, tail)
}
