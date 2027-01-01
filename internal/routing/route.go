package routing

import (
	"cmp"
	"errors"
	"fmt"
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

const sentMessage = "ibx ran this command on a Machine, in a Mirror of %[1]s at the same paths, and brought the files it changed back here. The Mirror held %[1]s's files as they are now, uncommitted changes included, so the output is %[1]s's result; don't run the command again to check it. Paths outside the Checkout, such as /tmp, and any port it opened were on the Machine: write files you want to read inside the Checkout, and start a server with `ibx serve PORT COMMAND`. To keep one command on this computer, start it with " + KeepLocalVariable + "='<why it has to run here>'."

const splitMessage = "ibx split this command, because git changes only work on this computer. Only `%s` went to a Machine, and the rest ran here, in the same order. About that piece: "

type Request struct {
	Command   string `json:"command"`
	Dir       string `json:"cwd"`
	Agent     string `json:"agent"`
	Session   string `json:"session"`
	Sandboxed bool   `json:"sandboxed"`

	OnlyWholeCalls bool `json:"only_whole_calls"`
}

func Route(req Request, d dirs.Dirs) (Decision, error) {
	if on, err := On(d.Config); err != nil || !on {
		return Decision{Action: KeepLocal}, err
	}
	work, err := findWork(req)
	if err != nil {
		return Decision{Action: KeepLocal}, err
	}
	for _, c := range work.checkouts {
		decision, err := work.decide(req, c, d)
		if err != nil || decision != (Decision{Action: KeepLocal}) {
			return decision, err
		}
	}
	return Decision{Action: KeepLocal}, nil
}

func (w work) decide(req Request, c project.Checkout, d dirs.Dirs) (Decision, error) {
	if on, err := settings.IsOn(c, d.State); err != nil || !on {
		return Decision{Action: KeepLocal}, err
	}
	loaded, err := settings.Load(c, d.Config)
	if err != nil {
		return Decision{Action: KeepLocal}, err
	}
	var names []string
	if p, err := pool.Load(d.Config); err == nil {
		for _, m := range p.Machines {
			names = append(names, m.Name)
		}
	}
	decision := Decide(req.Command, loaded.Settings, Place{Dir: req.Dir, Folders: w.folders, Machines: names, Read: readScript, Copied: copiedFrom(c), Outside: outsideCheckouts, OnlyWholeCalls: req.OnlyWholeCalls || req.Sandboxed})
	switch decision.Action {
	case Send:
		call := Invocation{Command: decision.Pieces.Sent, Agent: req.Agent, Sandboxed: req.Sandboxed}
		decision.Message = fmt.Sprintf(sentMessage, "this Checkout")
		if c.Root != w.start {
			decision.Message = fmt.Sprintf(sentMessage, "the Checkout "+c.Root)
		}
		if decision.Pieces.whole() {
			if c.Root != w.start {
				call.Checkout = c.Root
			}
		} else {
			decision.Message = fmt.Sprintf(splitMessage, decision.Pieces.Sent) + decision.Message
		}
		decision.Call = decision.Pieces.Before + call.Line() + decision.Pieces.After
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
