package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/QuantumFF/ibx/internal/report"
	"github.com/QuantumFF/ibx/internal/update"
)

const updateUsage = "usage: ibx update | ibx update auto on|off | ibx update rollback | ibx update status"

func updater() (update.Updater, error) {
	return update.New(version, resolveDirs())
}

func updateCommand(args []string) error {
	u, err := updater()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 0:
		return printed(u.Install())
	case len(args) == 1 && args[0] == "scheduled":
		if err := printed(u.InstallUnlessSkipped()); err != nil {
			report.Say(err.Error())
		}
		return nil
	case len(args) == 1 && args[0] == "rollback":
		return printed(u.RollBack())
	case len(args) == 1 && args[0] == "status":
		return showUpdates(u)
	case len(args) == 2 && args[0] == "auto" && (args[1] == "on" || args[1] == "off"):
		return printed(u.SetAutomatic(args[1] == "on"))
	}
	return errors.New(updateUsage)
}

func printed(said string, err error) error {
	if said != "" {
		_, _ = fmt.Fprintln(os.Stdout, said)
	}
	return err
}

func showUpdates(u update.Updater) error {
	s, err := u.Status()
	if err != nil {
		return err
	}
	automatic := "off"
	if s.Automatic {
		automatic = "on"
	}
	fmt.Printf("ibx %s\nprogram %s\nautomatic updates %s\n", s.Installed, s.Program, automatic)
	if !s.Checked.IsZero() {
		fmt.Printf("last check %s\n", s.Checked.Local().Format(time.DateTime))
	}
	if s.Problem != "" {
		fmt.Printf("the last check failed: %s\n", s.Problem)
	}
	if s.Skipping {
		fmt.Println("automatic updates skip the build you went back from")
	}
	if s.Unsigned {
		fmt.Println("nothing checked who built the last update, because ibx found no gh on PATH")
	}
	if s.Previous != "" {
		fmt.Printf("ibx update rollback goes back to %s\n", s.Previous)
	}
	if s.Refusal != "" {
		fmt.Println(s.Refusal)
	}
	return nil
}
