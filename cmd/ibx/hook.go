package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/QuantumFF/ibx/internal/hooks/antigravity"
	"github.com/QuantumFF/ibx/internal/hooks/claudecode"
	"github.com/QuantumFF/ibx/internal/hooks/codex"
	"github.com/QuantumFF/ibx/internal/routing"
	"github.com/QuantumFF/ibx/internal/terminal"
)

const hookUsage = "usage: ibx hook AGENT | ibx hook install AGENT | ibx hook remove AGENT (AGENT: claude-code, codex, antigravity)"

func hookCommand(args []string) error {
	switch {
	case len(args) == 1 && args[0] == claudecode.Agent:
		return answerHook(claudecode.Reply)
	case len(args) == 1 && args[0] == codex.Agent:
		d := resolveDirs()
		return codex.Hook(os.Stdin, os.Stdout, func(req routing.Request) (routing.Decision, error) {
			return routing.Route(req, d)
		})
	case len(args) == 1 && args[0] == antigravity.Agent:
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		return antigravity.Hook(os.Stdin, os.Stdout, wd, resolveDirs())
	case len(args) == 2 && args[0] == "install" && args[1] == claudecode.Agent:
		return installClaudeCode()
	case len(args) == 2 && args[0] == "remove" && args[1] == claudecode.Agent:
		file := claudecode.SettingsFile(os.Getenv)
		if err := claudecode.Remove(file); err != nil {
			return err
		}
		fmt.Printf("Removed the Claude Code hook from %s.\n", file)
		return nil
	case len(args) == 2 && args[0] == "install" && args[1] == codex.Agent:
		return installCodex()
	case len(args) == 2 && args[0] == "remove" && args[1] == codex.Agent:
		home, err := codex.FindHome(os.Getenv)
		if err != nil {
			return err
		}
		return codex.Remove(home, os.Stdout)
	case len(args) == 2 && args[0] == "install" && args[1] == antigravity.Agent:
		return installAntigravity()
	case len(args) == 2 && args[0] == "remove" && args[1] == antigravity.Agent:
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		return antigravity.Remove(antigravity.FilesIn(home), os.Stdout)
	}
	return errors.New(hookUsage)
}

func installClaudeCode() error {
	ibx, err := os.Executable()
	if err != nil {
		return err
	}
	file := claudecode.SettingsFile(os.Getenv)
	approvals, err := claudecode.Install(file, ibx)
	if err != nil {
		return err
	}
	fmt.Printf("Installed the Claude Code hook in %s.\n", file)
	for _, a := range approvals {
		fmt.Println("\n" + a)
	}
	if note := pathNote(ibx); note != "" {
		fmt.Println("\n" + note)
	}
	return nil
}

func installCodex() error {
	home, err := codex.FindHome(os.Getenv)
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := codex.Install(codex.Setup{
		Home:        home,
		IBX:         self,
		In:          os.Stdin,
		Out:         os.Stdout,
		Interactive: terminal.Is(os.Stdin),
	}); err != nil {
		return err
	}
	if note := pathNote(self); note != "" {
		fmt.Println("\n" + note)
	}
	return nil
}

func installAntigravity() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	return antigravity.Install(antigravity.Setup{
		Files:       antigravity.FilesIn(home),
		IBX:         self,
		In:          os.Stdin,
		Out:         os.Stdout,
		Interactive: terminal.Is(os.Stdin),
	})
}

func answerHook(reply func([]byte, func(routing.Request) (routing.Decision, error)) ([]byte, error)) error {
	message, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	d := resolveDirs()
	out, err := reply(message, func(req routing.Request) (routing.Decision, error) {
		if req.Dir == "" {
			wd, err := os.Getwd()
			if err != nil {
				return routing.Decision{}, err
			}
			req.Dir = wd
		}
		return routing.Route(req, d)
	})
	if err != nil || out == nil {
		return err
	}
	_, err = os.Stdout.Write(append(out, '\n'))
	return err
}

func pathNote(ibx string) string {
	onPath, err := exec.LookPath("ibx")
	if err != nil {
		return fmt.Sprintf("ibx isn't on your PATH, but a sent command calls it by name. Put %s on PATH as ibx.", ibx)
	}
	same := func(p string) string {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			return resolved
		}
		return p
	}
	if same(onPath) != same(ibx) {
		return fmt.Sprintf("A sent command calls ibx by name, and the ibx on your PATH is %s, not this one (%s).", onPath, ibx)
	}
	return ""
}
