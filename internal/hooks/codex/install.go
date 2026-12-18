package codex

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

type Setup struct {
	Home        Home
	IBX         string
	In          io.Reader
	Out         io.Writer
	Interactive bool
}

func Install(s Setup) error {
	agreed, err := s.Home.ruleAgreed()
	if err != nil {
		return err
	}
	if !agreed {
		if !s.Interactive {
			return fmt.Errorf("ibx needs a rule in %s that lets `ibx run` leave Codex's sandbox, and only a person can agree to that. Nothing changed. Run `ibx hook install codex` in an interactive terminal", s.Home.RulePath())
		}
		yes, err := s.agreeToRule()
		if err != nil || !yes {
			return err
		}
		if err := s.Home.writeRule(); err != nil {
			return err
		}
	}
	p, err := s.Home.placeHook(HookCommand(s.IBX))
	if err != nil {
		return err
	}
	config, err := s.Home.loadConfig()
	if err != nil {
		return err
	}
	others, err := s.Home.otherShellHooksInHooksFile()
	if err != nil {
		return err
	}
	others = append(others, config.otherShellHooks()...)
	var b strings.Builder
	fmt.Fprintf(&b, "Installed the Codex hook in %s.\n", s.Home.HooksPath())
	if len(others) > 0 {
		fmt.Fprintf(&b, "\nOther hooks also see Codex's shell commands:\n  %s\nIf one of them rewrites a command too, Codex keeps the rewrite of whichever hook finishes last, so a command may skip ibx or lose the other hook's change.\n", strings.Join(others, "\n  "))
	}
	if p.changed || !s.Home.trusted(config, p) {
		b.WriteString("\nCodex skips a new or changed hook until you trust it: start Codex, open /hooks and trust ibx's hook. Until then Codex's commands run as before.\n")
	}
	_, err = io.WriteString(s.Out, b.String())
	return err
}

func (s Setup) agreeToRule() (bool, error) {
	question := fmt.Sprintf(`ibx needs to run outside Codex's sandbox, because the sandbox blocks the SSH connections that reach your Machines. ibx would add this rule to %s:

%s
Risk: Codex runs every command that starts with "ibx run --agent codex --sandboxed" outside Codex's sandbox without asking, so each command Codex sends through ibx leaves the sandbox too. It runs on your Machines with all of your rights there, and an agent that writes such a command itself gets the same freedom. ibx never runs these commands on this computer: one that has to run here is handed back to Codex, to run inside its sandbox.

Add the rule and ibx's hook? [y/N] `, s.Home.RulePath(), Rule)
	if _, err := io.WriteString(s.Out, question); err != nil {
		return false, err
	}
	answer, err := bufio.NewReader(s.In).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true, nil
	}
	_, err = io.WriteString(s.Out, "Nothing changed, so Codex's commands stay in its sandbox.\n")
	return false, err
}

func Remove(h Home, out io.Writer) error {
	removed, err := h.removeHook()
	if err != nil {
		return err
	}
	ruleRemoved, err := h.removeRule()
	if err != nil {
		return err
	}
	var b strings.Builder
	if removed {
		fmt.Fprintf(&b, "Removed the Codex hook from %s.\n", h.HooksPath())
	} else {
		fmt.Fprintf(&b, "%s holds no ibx hook.\n", h.HooksPath())
	}
	if ruleRemoved {
		fmt.Fprintf(&b, "Removed the sandbox rule %s.\n", h.RulePath())
	}
	_, err = io.WriteString(out, b.String())
	return err
}
