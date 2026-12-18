package antigravity

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/QuantumFF/ibx/internal/sandbox"
)

type Setup struct {
	Files       Files
	IBX         string
	State       string
	In          io.Reader
	Out         io.Writer
	Interactive bool
}

func Install(s Setup) error {
	on, err := s.Files.sandboxOn()
	if err != nil {
		return err
	}
	if on {
		agreed, err := s.agreeToRule()
		if err != nil || !agreed {
			return err
		}
	}
	if err := s.Files.installHook("'" + strings.ReplaceAll(s.IBX, "'", `'\''`) + "' hook " + Agent); err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Added the hook %s to %s, which Antigravity CLI shares with the Antigravity App and IDE. Heavy commands in turned-on Projects now go to ibx.\n", hookName, s.Files.Hooks)
	fmt.Fprintf(&b, "Antigravity CLI's docs mention no approval for hooks in that file. If it asks you to approve the hook %s, approve it; until then its commands run on this computer.\n", hookName)
	if on {
		b.WriteString("If Antigravity CLI asks you to approve a command that starts with `ibx run`, that is ibx sending a heavy command to a Machine.\n")
	} else {
		fmt.Fprintf(&b, "Antigravity CLI's sandbox is off in %s. If you turn it on, or start agy with --sandbox, run `ibx hook install antigravity` again: ibx then needs a rule to work from inside it.\n", s.Files.Settings)
	}
	_, err = io.WriteString(s.Out, b.String())
	return err
}

func (s Setup) agreeToRule() (bool, error) {
	has, err := s.Files.hasRule()
	if err != nil {
		return false, err
	}
	if has {
		return true, sandbox.Allow(s.State, Agent)
	}
	if !s.Interactive {
		return false, fmt.Errorf("ibx needs a rule in %s that lets `ibx run` leave the sandbox of Antigravity CLI, which is on, and only a person can agree to that. Nothing changed. Run `ibx hook install antigravity` in an interactive terminal", s.Files.Settings)
	}
	question := fmt.Sprintf(`Antigravity CLI's sandbox is on. It hides ~/.ssh and lets only web traffic out, so ibx can't reach your Machines from inside it.
ibx will add this rule to permissions.allow in %s:

    %s

Antigravity CLI then runs every command that starts with "ibx run" outside its sandbox, without asking. The commands the hook sends to ibx run on your Machines with the Checkout's files, not in the sandbox, and an agent could write such a command itself.
Commands that stay on this computer still run in the sandbox, and ibx hands back to Antigravity CLI any command it would otherwise run here.
Add the rule? [y/N] `, s.Files.Settings, Rule)
	if _, err := io.WriteString(s.Out, question); err != nil {
		return false, err
	}
	answer, err := bufio.NewReader(s.In).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
	default:
		_, err := io.WriteString(s.Out, "Nothing changed, so Antigravity CLI's commands keep running on this computer.\n")
		return false, err
	}
	if err := s.Files.addRule(); err != nil {
		return false, err
	}
	return true, sandbox.Allow(s.State, Agent)
}

func Remove(f Files, state string, out io.Writer) error {
	removed, err := f.removeHook()
	if err != nil {
		return err
	}
	left, err := sandbox.Left(state, Agent)
	if err != nil {
		return err
	}
	var b strings.Builder
	if removed {
		fmt.Fprintf(&b, "Removed the hook %s from %s.\n", hookName, f.Hooks)
	} else {
		fmt.Fprintf(&b, "%s holds no hook %s.\n", f.Hooks, hookName)
	}
	if left {
		if err := f.removeRule(); err != nil {
			return err
		}
		if err := sandbox.Withdraw(state, Agent); err != nil {
			return err
		}
		fmt.Fprintf(&b, "Removed the rule %s from %s.\n", Rule, f.Settings)
	}
	_, err = io.WriteString(out, b.String())
	return err
}
