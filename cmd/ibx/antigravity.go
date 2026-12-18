package main

import (
	"errors"
	"os"

	"github.com/QuantumFF/ibx/internal/antigravity"
	"github.com/QuantumFF/ibx/internal/terminal"
)

func antigravityHook() error {
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	return antigravity.Hook(os.Stdin, os.Stdout, wd, resolveDirs())
}

func hookCommand(action, agent string) error {
	if agent != antigravity.Agent {
		return errors.New("usage: ibx hook install|remove antigravity")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	files := antigravity.FilesIn(home)
	if action == "remove" {
		return antigravity.Remove(files, resolveDirs().State, os.Stdout)
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	return antigravity.Install(antigravity.Setup{
		Files:       files,
		IBX:         self,
		State:       resolveDirs().State,
		In:          os.Stdin,
		Out:         os.Stdout,
		Interactive: terminal.Is(os.Stdin),
	})
}
