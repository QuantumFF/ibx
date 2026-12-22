package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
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
	case len(args) == 2 && args[0] == "settings":
		return showMachineSettings(d, args[1])
	case len(args) == 2 && args[0] == "pause":
		return showMachineSettings(d, args[1], helper.SettingChange{Name: "paused", Value: "true"})
	case len(args) == 2 && args[0] == "resume":
		return showMachineSettings(d, args[1], helper.SettingChange{Name: "paused", Value: "false"})
	case len(args) == 2 && args[0] == "env":
		return showMachineEnv(d, args[1])
	case len(args) == 3 && args[0] == "env" && args[1] == "set":
		return setMachineEnv(d, args[2])
	case len(args) >= 4 && args[0] == "set":
		return showMachineSettings(d, args[1], helper.SettingChange{Name: args[2], Value: strings.Join(args[3:], " ")})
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
	_ = warnMissingPrograms(d, name, nil)
	return nil
}

func showMachineEnv(d dirs.Dirs, name string) error {
	env, err := machine.Env(d, name, nil, nil)
	if err != nil {
		return err
	}
	if env.Text == "" {
		report.Say(fmt.Sprintf("%s has no Run Environment; `ibx machine env set %[1]s < FILE` saves one", name))
	}
	fmt.Print(env.Text)
	return nil
}

func setMachineEnv(d dirs.Dirs, name string) error {
	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	if len(input) == 0 {
		return fmt.Errorf("standard input was empty, so the Run Environment of %s stays as it was; `echo | ibx machine env set %[1]s` empties it", name)
	}
	text := string(input)
	if err := warnMissingPrograms(d, name, &text); err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		fmt.Printf("Emptied the Run Environment of %s.\n", name)
	} else {
		fmt.Printf("Saved the Run Environment of %s; its Runs and Setup Scripts source it first.\n", name)
	}
	return nil
}

func warnMissingPrograms(d dirs.Dirs, name string, text *string) error {
	wd, _ := os.Getwd()
	env, err := machine.Env(d, name, text, machine.HeavyPrograms(d, wd))
	switch {
	case err != nil && text != nil:
		return err
	case err != nil:
		report.Say(fmt.Sprintf("ibx couldn't look for the programs of heavy commands on %s: %v", name, err))
	default:
		if warning := machine.MissingWarning(name, env.Missing); warning != "" {
			report.Say(warning)
		}
	}
	return nil
}

func showMachineSettings(d dirs.Dirs, name string, changes ...helper.SettingChange) error {
	settings, err := machine.Settings(d, name, changes...)
	if err != nil {
		return err
	}
	for _, v := range settings.Values() {
		fmt.Println(v.Name, v.Value)
	}
	return nil
}

func listMachines() error {
	machines, err := machine.Pool(resolveDirs())
	if err != nil {
		return err
	}
	for _, m := range machines {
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
