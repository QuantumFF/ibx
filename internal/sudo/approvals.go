package sudo

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/keyring"
	"github.com/QuantumFF/ibx/internal/project"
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
				Title:   w.title(),
				Detail:  w.Command + "\n",
				Grant:   func() error { return Open(state).Approve(w.Machine, w.Command, time.Now()) },
				Also: []approval.Choice{{
					Answer: "a",
					Means:  "yes, on every Machine, later ones included",
					Grant:  func() error { return Open(state).Approve(AllMachines, w.Command, time.Now()) },
				}},
				After:   func(p *terminal.Prompt) error { return askIfNeeded(p, kr, pool, w.Machine) },
				Machine: w.Machine,
			}
		}
		return requests, nil
	}
}

func (w Waiting) title() string {
	switch {
	case w.Project == "":
		return capitalised(w.Script) + " wants to run sudo"
	case w.Script == ProjectScript:
		return project.Name(w.Project) + "'s Setup Script wants to run sudo"
	}
	return capitalised(w.Script) + " wants to run sudo for " + project.Name(w.Project)
}

func capitalised(s string) string {
	return strings.ToUpper(s[:1]) + s[1:]
}

func askIfNeeded(p *terminal.Prompt, kr keyring.Keyring, pool func() ([]remote.Machine, error), name string) error {
	m, found, err := inPool(pool, name)
	if err != nil || !found {
		return err
	}
	needs, err := NeedsPassword(m)
	if err != nil {
		return p.Say(fmt.Sprintf("ibx couldn't ask %s whether sudo needs a password there (%v); it asks when a Run needs it.", name, err))
	}
	if !needs {
		return nil
	}
	if _, found, _ := kr.Get(name); found {
		return p.Say(fmt.Sprintf("Your keyring already holds the sudo password for %s.", name))
	}
	_, err = Ask(p, kr, m)
	return err
}

func inPool(pool func() ([]remote.Machine, error), name string) (remote.Machine, bool, error) {
	machines, err := pool()
	if err != nil {
		return remote.Machine{}, false, err
	}
	i := slices.IndexFunc(machines, func(m remote.Machine) bool { return m.Name == name })
	if i < 0 {
		return remote.Machine{}, false, nil
	}
	return machines[i], true, nil
}

type PasswordStep struct {
	Machine string
	Intro   string
}

type Followup struct {
	Ask  *PasswordStep
	Said string
}

func AfterApproval(kr keyring.Keyring, pool func() ([]remote.Machine, error), name string) (Followup, error) {
	m, found, err := inPool(pool, name)
	if err != nil || !found {
		return Followup{}, err
	}
	needs, err := NeedsPassword(m)
	if err != nil {
		return Followup{Said: fmt.Sprintf("ibx couldn't ask %s whether sudo needs a password there (%v); it asks when a Run needs it.", name, err)}, nil
	}
	if !needs {
		return Followup{}, nil
	}
	_, saved, unavailable := kr.Get(name)
	switch {
	case saved:
		return Followup{Said: fmt.Sprintf("Your keyring already holds the sudo password for %s.", name)}, nil
	case unavailable != nil:
		return Followup{Said: intro(name, unavailable) + " Run the command that needs it in an interactive terminal."}, nil
	}
	return Followup{Ask: &PasswordStep{Machine: name, Intro: intro(name, nil)}}, nil
}

func KeepPassword(kr keyring.Keyring, pool func() ([]remote.Machine, error), name, password string, save bool) (said string, worked bool, err error) {
	m, found, err := inPool(pool, name)
	if err != nil {
		return "", false, err
	}
	if !found {
		return "", false, fmt.Errorf("%s is not a Machine in the Pool; `ibx machine list` names them", name)
	}
	ok, err := works(m, password)
	if err != nil || !ok {
		return fmt.Sprintf("That password didn't work for sudo on %s.", name), false, err
	}
	if !save {
		return notSaved, true, nil
	}
	return keep(kr, name, password), true, nil
}
