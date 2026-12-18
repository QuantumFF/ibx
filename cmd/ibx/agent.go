package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/QuantumFF/ibx/internal/codex"
	"github.com/QuantumFF/ibx/internal/routing"
	"github.com/QuantumFF/ibx/internal/terminal"
)

const agentUsage = "usage: ibx agent install|remove codex"

func hookCommand(agent string) error {
	if agent != codex.Agent {
		return errors.New("usage: ibx hook codex")
	}
	d := resolveDirs()
	return codex.Hook(os.Stdin, os.Stdout, func(req routing.Request) (routing.Decision, error) {
		return routing.Route(req, d)
	})
}

func agentCommand(args []string) error {
	if len(args) != 2 || args[1] != codex.Agent {
		return errors.New(agentUsage)
	}
	home, err := codex.FindHome(os.Getenv)
	if err != nil {
		return err
	}
	switch args[0] {
	case "install":
		return installCodex(home)
	case "remove":
		if err := home.Remove(); err != nil {
			return err
		}
		fmt.Println("Removed ibx's hook and sandbox rule from Codex.")
		return nil
	}
	return errors.New(agentUsage)
}

func installCodex(home codex.Home) error {
	agreed, err := home.RuleAgreed()
	if err != nil {
		return err
	}
	if !agreed {
		if !terminal.Is(os.Stdin) {
			return errors.New("ibx agent install codex asks a person to agree to a Codex sandbox rule, so it runs only in an interactive terminal")
		}
		if !askForRule(home, os.Stdin, os.Stdout) {
			fmt.Println("Nothing was installed; Codex's commands stay in its sandbox.")
			return nil
		}
	}
	ibx, err := os.Executable()
	if err != nil {
		return err
	}
	installed, err := home.Install(ibx)
	if err != nil {
		return err
	}
	fmt.Printf("Installed ibx's hook in %s.\n", home.Path)
	if len(installed.OtherRewrites) > 0 {
		fmt.Printf("\nOther hooks also see Codex's shell commands:\n  %s\nIf one of them rewrites a command too, Codex keeps the rewrite of whichever hook finishes last, so a command may skip ibx or lose the other hook's change.\n",
			strings.Join(installed.OtherRewrites, "\n  "))
	}
	if installed.NeedsApproval {
		fmt.Println("\nCodex skips a new or changed hook until you trust it: start Codex, open /hooks and trust ibx's hook. Until then Codex's commands run as before.")
	}
	return nil
}

func askForRule(home codex.Home, in io.Reader, out io.Writer) bool {
	_, _ = fmt.Fprintf(out, `ibx needs to run outside Codex's sandbox, because the sandbox blocks the SSH connections that reach your Machines. ibx would add this rule to %s:

%s
Risk: Codex runs every command that starts with "ibx run --agent codex --sandboxed" outside Codex's sandbox without asking, so each command Codex sends through ibx leaves the sandbox too. It runs on your Machines with all of your rights there, and an agent that writes such a command itself gets the same freedom. ibx never runs these commands on this computer: one that has to run here is handed back to Codex, to run inside its sandbox.

Add the rule and ibx's hook? [y/N] `, home.RulePath(), codex.Rule)
	answer, _ := bufio.NewReader(in).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	}
	return false
}
