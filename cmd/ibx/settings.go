package main

import (
	"fmt"
	"os"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/known"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/settings"
)

func printSettings() error {
	d, err := dirs.Resolve(version, os.Getenv)
	if err != nil {
		return err
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	checkout, err := project.Find(wd)
	if err != nil {
		return err
	}
	if err := known.Remember(d.State, checkout); err != nil {
		return err
	}
	trust, err := settings.CheckTrust(checkout, d.State)
	if err != nil {
		return err
	}
	if trust == settings.WaitingForApproval {
		fmt.Printf("%s waits for approval; list what waits with: ibx approvals\n", settings.ProjectFile(checkout))
	}
	loaded, err := settings.Load(checkout, d.Config)
	if err != nil {
		return err
	}
	for _, f := range loaded.Files {
		missing := ""
		if !f.Found {
			missing = " (none)"
		}
		fmt.Printf("%s file %s%s\n", f.Source, f.Path, missing)
	}
	fmt.Println()
	for _, v := range loaded.Values {
		fmt.Printf("%s = %s  %s\n", v.Key, v.Value, v.Source)
	}
	return nil
}
