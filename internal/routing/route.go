package routing

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/pool"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/session"
	"github.com/QuantumFF/ibx/internal/settings"
)

const offFile = "routing-off"

const sentMessage = "ibx ran this command on a Machine, in a Mirror of this Checkout at the same paths, and brought the files it changed back here. The Mirror held this Checkout's files as they are now, uncommitted changes included, so the output is this Checkout's result; don't run the command again to check it. Paths outside the Checkout, such as /tmp, and any port it opened were on the Machine: write files you want to read inside the Checkout, and start a server with `ibx serve PORT COMMAND`. To keep one command on this computer, start it with " + KeepLocalVariable + "='<why it has to run here>'."

type Request struct {
	Command   string `json:"command"`
	Dir       string `json:"cwd"`
	Agent     string `json:"agent"`
	Session   string `json:"session"`
	Sandboxed bool   `json:"sandboxed"`
}

func Route(req Request, d dirs.Dirs) (Decision, error) {
	if on, err := On(d.Config); err != nil || !on {
		return Decision{Action: KeepLocal}, err
	}
	c, err := project.Find(req.Dir)
	if errors.Is(err, project.ErrNotACheckout) || errors.Is(err, fs.ErrNotExist) {
		return Decision{Action: KeepLocal}, nil
	}
	if err != nil {
		return Decision{Action: KeepLocal}, err
	}
	if on, err := settings.IsOn(c, d.State); err != nil || !on {
		return Decision{Action: KeepLocal}, err
	}
	loaded, err := settings.Load(c, d.Config)
	if err != nil {
		return Decision{Action: KeepLocal}, err
	}
	machines, err := pool.Load(d.Config)
	if err != nil {
		return Decision{Action: KeepLocal}, err
	}
	names := make([]string, len(machines.Machines))
	for i, m := range machines.Machines {
		names[i] = m.Name
	}
	decision := Decide(req.Command, loaded.Settings, Place{Dir: req.Dir, Machines: names, Read: readScript, Copied: copiedFrom(c)})
	switch decision.Action {
	case Send:
		decision.Call = Invocation{Command: req.Command, Agent: req.Agent, Sandboxed: req.Sandboxed}.Line()
		decision.Message = sentMessage
	case KeepLocal, KeepLocalWithAdvice:
		if decision.Reason != "" {
			err = logKeptLocal(req, c, decision, d.State)
		}
	}
	return decision, err
}

func logKeptLocal(req Request, c project.Checkout, decision Decision, stateDir string) error {
	now := time.Now()
	sender, err := os.Hostname()
	if err != nil {
		sender = "unknown"
	}
	return runlog.Append(stateDir, runlog.Entry{
		Kind:     runlog.KindLocal,
		Start:    now,
		End:      now,
		Command:  req.Command,
		Checkout: c.Root,
		Project:  c.ProjectID,
		Dir:      req.Dir,
		Sender:   sender,
		Agent:    req.Agent,
		Session:  cmp.Or(session.Of(os.Getenv), req.Session),
		Reason:   decision.Reason,
	})
}

func On(configDir string) (bool, error) {
	_, err := os.Stat(filepath.Join(configDir, offFile))
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	return false, err
}

func SetOn(configDir string, on bool) error {
	path := filepath.Join(configDir, offFile)
	if on {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, nil, 0o644)
}
