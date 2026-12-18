package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/QuantumFF/ibx/internal/sudo"
)

func sudoCommand(args []string) error {
	d := resolveDirs()
	switch {
	case len(args) == 2 && args[0] == "password":
		return sudo.SavePassword(d, args[1], os.Stdin, os.Stdout)
	case len(args) == 2 && args[0] == "forget":
		message, err := sudo.Forget(sudo.Keyring(d.Keyring), args[1])
		if err == nil {
			fmt.Println(message)
		}
		return err
	}
	return errors.New("usage: ibx sudo password MACHINE | ibx sudo forget MACHINE")
}
