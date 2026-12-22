package sudo

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/keyring"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/terminal"
)

const ProjectScript = "the Project's Setup Script"

type Script struct {
	Name     string
	Commands []string
}

type Need struct {
	State   string
	Keyring keyring.Keyring
	Machine remote.Machine
	Project string
	Scripts []Script
	Prompt  *terminal.Prompt
}

func Prepare(n Need) (password string, err error) {
	var waiting []Waiting
	for _, s := range n.Scripts {
		w, err := Open(n.State).Wait(n.Machine.Name, n.Project, s, time.Now())
		if err != nil {
			return "", err
		}
		waiting = append(waiting, w...)
	}
	if len(waiting) > 0 {
		return "", waitingError(n.Machine.Name, waiting)
	}
	needs, err := NeedsPassword(n.Machine)
	if err != nil || !needs {
		return "", err
	}
	saved, found, unavailable := n.Keyring.Get(n.Machine.Name)
	if found {
		return saved, nil
	}
	if n.Prompt != nil {
		return Ask(n.Prompt, n.Keyring, n.Machine)
	}
	if errors.Is(unavailable, keyring.ErrUnavailable) {
		return "", fmt.Errorf("the approved sudo commands on %s need your person's sudo password there, and ibx can't keep it, because %v, so ibx asks for it each time. Ask your person to run this command themselves in an interactive terminal", n.Machine.Name, unavailable)
	}
	if unavailable != nil {
		return "", unavailable
	}
	return "", fmt.Errorf("the approved sudo commands on %s need your person's sudo password there, and it isn't saved. Ask your person to run `ibx sudo password %[1]s` in an interactive terminal, or to run this command themselves in one", n.Machine.Name)
}

func waitingError(machine string, waiting []Waiting) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s didn't run on %s, because its sudo commands wait for a person's approval:\n", waiting[0].Script, machine)
	for _, w := range waiting {
		fmt.Fprintf(&b, "  %s  `%s`\n", w.ID(), w.Command)
	}
	b.WriteString("Ask your person to approve each with `ibx approve NAME` in an interactive terminal, or on the Approvals page of `ibx dashboard`; the command didn't run")
	return errors.New(b.String())
}
