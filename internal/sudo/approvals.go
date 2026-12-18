package sudo

import (
	"fmt"
	"slices"
	"time"

	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/keyring"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/terminal"
)

func WaitingApprovals(state string, kr keyring.Keyring, pool func() ([]remote.Machine, error)) approval.Source {
	return func() ([]approval.Request, error) {
		waiting, err := Open(state).Waiting()
		if err != nil {
			return nil, err
		}
		requests := make([]approval.Request, len(waiting))
		for i, w := range waiting {
			requests[i] = approval.Request{
				ID:      w.ID(),
				Summary: fmt.Sprintf("a sudo command in %s, to run on %s", w.Script, w.Machine),
				Detail:  w.Command + "\n",
				Grant:   func() error { return Open(state).Approve(w.Machine, w.Command, time.Now()) },
				Also: []approval.Choice{{
					Answer: "a",
					Means:  "yes, on every Machine, later ones included",
					Grant:  func() error { return Open(state).Approve(AllMachines, w.Command, time.Now()) },
				}},
				After: func(p *terminal.Prompt) error { return askIfNeeded(p, kr, pool, w.Machine) },
			}
		}
		return requests, nil
	}
}

func askIfNeeded(p *terminal.Prompt, kr keyring.Keyring, pool func() ([]remote.Machine, error), name string) error {
	machines, err := pool()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(machines, func(m remote.Machine) bool { return m.Name == name })
	if i < 0 {
		return nil
	}
	needs, err := NeedsPassword(machines[i])
	if err != nil {
		return p.Say(fmt.Sprintf("ibx couldn't ask %s whether sudo needs a password there (%v); it asks when a Run needs it.", name, err))
	}
	if !needs {
		return nil
	}
	if _, found, _ := kr.Get(name); found {
		return p.Say(fmt.Sprintf("Your keyring already holds the sudo password for %s.", name))
	}
	_, err = Ask(p, kr, machines[i])
	return err
}
