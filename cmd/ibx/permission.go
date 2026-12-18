package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/permission"
	"github.com/QuantumFF/ibx/internal/pool"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/settings"
	"github.com/QuantumFF/ibx/internal/terminal"
	"github.com/QuantumFF/ibx/internal/withheld"
)

func permissionCommand(args []string) error {
	d := resolveDirs()
	store := permission.Open(d.State)
	switch {
	case len(args) == 1 && args[0] == "list":
		list, err := store.List()
		if err != nil {
			return err
		}
		for _, p := range list {
			fmt.Printf("%s\t%s\tgiven %s\n", p.Project, p.Machine, p.Given.Format(time.RFC3339))
		}
		return nil
	case len(args) == 2 && args[0] == "allow":
		return allow(d, store, args[1])
	case len(args) == 2 && args[0] == "withdraw":
		return withdraw(d, store, args[1])
	}
	return errors.New(usage)
}

func currentCheckout() (project.Checkout, error) {
	wd, err := os.Getwd()
	if err != nil {
		return project.Checkout{}, err
	}
	return project.Find(wd)
}

func inPool(d dirs.Dirs, machine string) error {
	p, err := pool.Load(d.Config)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(p.Machines, func(m pool.Machine) bool { return m.Name == machine }) {
		return fmt.Errorf("%s is not in the Pool; `ibx machine list` names the Machines", machine)
	}
	return nil
}

func allow(d dirs.Dirs, store permission.Store, machine string) error {
	c, err := currentCheckout()
	if err != nil {
		return err
	}
	if err := inPool(d, machine); err != nil {
		return err
	}
	if !terminal.Is(os.Stdin) {
		return fmt.Errorf("only a person can allow Withheld Files and Project Secrets on a Machine; ask your person to run `ibx permission allow %s` in a terminal inside %s", machine, c.Root)
	}
	loaded, err := settings.Load(c, d.Config)
	if err != nil {
		return err
	}
	files, err := checkoutsync.WithheldFiles(c.Root, withheld.Rules{Patterns: loaded.Settings.Withheld})
	if err != nil {
		return err
	}
	present := "none yet"
	if len(files) > 0 {
		present = strings.Join(files, ", ")
	}
	fmt.Printf("This lets every Checkout of the Project %s copy its Withheld Files to the Machine %s and give its Project Secrets to Runs there.\n", c.ProjectID, machine)
	fmt.Printf("Withheld Files in %s: %s\n", c.Root, present)
	fmt.Printf("`ibx permission withdraw %s` takes it back and deletes the copies.\n", machine)
	fmt.Print("Allow? [y/N] ")
	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && answer == "" {
		return err
	}
	if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
		fmt.Println("Nothing allowed.")
		return nil
	}
	if err := store.Allow(c.ProjectID, machine, time.Now()); err != nil {
		return err
	}
	fmt.Printf("Allowed the Project %s on the Machine %s.\n", c.ProjectID, machine)
	return nil
}

func withdraw(d dirs.Dirs, store permission.Store, machine string) error {
	c, err := currentCheckout()
	if err != nil {
		return err
	}
	if err := store.Withdraw(c.ProjectID, machine); err != nil {
		return err
	}
	fmt.Printf("Withdrew the permission of the Project %s on the Machine %s.\n", c.ProjectID, machine)
	m := remote.Machine{Name: machine}
	path, err := helper.Install(m, d.Helpers)
	if err != nil {
		return fmt.Errorf("the copied Withheld Files stay on %s until it can be reached; run `ibx permission withdraw %s` again then: %w", machine, machine, err)
	}
	removed, err := checkoutsync.RemoveWithheld(d.State, m, path, c.ProjectID)
	for _, r := range removed {
		fmt.Printf("Deleted from %s: %s\n", r.Mirror, strings.Join(r.Files, ", "))
	}
	if err != nil {
		return fmt.Errorf("some copied Withheld Files may stay on %s; run `ibx permission withdraw %s` again: %w", machine, machine, err)
	}
	return nil
}
