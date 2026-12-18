package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/machine"
	"github.com/QuantumFF/ibx/internal/pool"
	"github.com/QuantumFF/ibx/internal/report"
	"github.com/QuantumFF/ibx/internal/terminal"
)

func machineCommand(args []string) error {
	d := resolveDirs()
	switch {
	case len(args) == 2 && args[0] == "add":
		return addMachine(args[1])
	case len(args) == 2 && args[0] == "remove":
		if err := machine.Remove(d, args[1]); err != nil {
			return err
		}
		fmt.Printf("Removed %s with its Mirrors and helper.\n", args[1])
		return nil
	case len(args) == 3 && args[0] == "remove" && args[1] == "--forget":
		if err := machine.Forget(d, args[2]); err != nil {
			return err
		}
		report.Say("took " + args[2] + " out of the Pool; its Mirrors and helper stay on it")
		return nil
	case len(args) == 1 && args[0] == "list":
		return listMachines()
	case len(args) == 1 && args[0] == "suggest":
		return suggestMachines(d)
	case len(args) == 1 && args[0] == "add":
		if err := suggestMachines(d); err != nil {
			return err
		}
		return errors.New("name the Machine to add: `ibx machine add NAME`")
	}
	return errors.New(usage)
}

func addMachine(name string) error {
	d := resolveDirs()
	if err := pool.CheckName(name); err != nil {
		return err
	}
	if in, err := pool.Contains(d.Config, name); err != nil || in {
		if in {
			report.Say(name + " is already in the Pool")
		}
		return err
	}
	r, err := machine.Check(d, name)
	if err != nil {
		return err
	}
	fmt.Print(r.Describe())
	if err := r.Ready(); err != nil {
		r.Decline()
		return err
	}
	if !terminal.Is(os.Stdin) {
		r.Decline()
		return fmt.Errorf("adding a Machine installs ibx's helper on it, so a person agrees in an interactive terminal; ask your person to run `ibx machine add %s`", name)
	}
	fmt.Printf("Install and add %s? [y/N] ", name)
	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && answer == "" {
		r.Decline()
		return err
	}
	if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
		r.Decline()
		fmt.Printf("Nothing installed; %s is not in the Pool.\n", name)
		return nil
	}
	result, err := machine.Add(r)
	if result.Command != "" {
		fmt.Printf("Test command `%s` on %s printed: %s\n", result.Command, name, result.Output)
	}
	if err != nil {
		return err
	}
	fmt.Printf("Added %s to the Pool.\n", name)
	return nil
}

func listMachines() error {
	p, err := pool.Load(resolveDirs().Config)
	if err != nil {
		return err
	}
	for _, m := range p.Machines {
		fmt.Println(m.Name)
	}
	return nil
}

func suggestMachines(d dirs.Dirs) error {
	s, err := machine.Suggest(d)
	if err != nil {
		return err
	}
	fmt.Print(s.Describe())
	return nil
}
