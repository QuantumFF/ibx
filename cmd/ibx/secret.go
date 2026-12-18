package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/QuantumFF/ibx/internal/secrets"
	"github.com/QuantumFF/ibx/internal/settings"
)

func secretCommand(args []string) error {
	d := resolveDirs()
	c, err := currentCheckout()
	if err != nil {
		return err
	}
	store := secrets.Store{Keyring: secrets.Keyring(d.Keyring), Project: c.ProjectID}
	switch {
	case len(args) == 2 && args[0] == "set":
		return secrets.SetFromTerminal(store, args[1], os.Stdin, os.Stdout)
	case len(args) == 2 && args[0] == "delete":
		message, err := secrets.Forget(store, args[1])
		if err == nil {
			fmt.Println(message)
		}
		return err
	case len(args) == 1 && args[0] == "list":
		loaded, err := settings.Load(c, d.Config)
		if err != nil {
			return err
		}
		list, err := store.List(loaded.Settings)
		if err != nil {
			return err
		}
		for _, s := range list {
			saved := "not saved"
			if s.Saved {
				saved = "saved"
			}
			fmt.Printf("%s\t%s\tneeded by %s\n", s.Name, saved, strings.Join(s.Commands, ", "))
		}
		return nil
	}
	return errors.New("usage: ibx secret set|delete NAME | ibx secret list")
}
