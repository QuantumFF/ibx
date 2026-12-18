package main

import (
	"errors"
	"os"

	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/known"
	"github.com/QuantumFF/ibx/internal/machine"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/settings"
	"github.com/QuantumFF/ibx/internal/sudo"
	"github.com/QuantumFF/ibx/internal/terminal"
)

func waitingApprovals() ([]approval.Request, error) {
	d := resolveDirs()
	sources := []approval.Source{sudo.WaitingApprovals(d.State, sudo.Keyring(d.Keyring), func() ([]remote.Machine, error) { return machine.Pool(d) })}
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	switch c, err := project.Find(wd); {
	case err == nil:
		if err := known.Remember(d.State, c); err != nil {
			return nil, err
		}
		sources = append(sources, settings.WaitingApprovals(c, d.State))
	case !errors.Is(err, project.ErrNotACheckout):
		return nil, err
	}
	return approval.Waiting(sources...)
}

func listApprovals() error {
	requests, err := waitingApprovals()
	if err != nil {
		return err
	}
	return approval.List(os.Stdout, requests)
}

func approve(id string) error {
	requests, err := waitingApprovals()
	if err != nil {
		return err
	}
	r, err := approval.Find(requests, id)
	if err != nil {
		return err
	}
	if !terminal.Is(os.Stdin) {
		return errors.New("ibx approve asks a person, so it runs only in an interactive terminal")
	}
	_, err = approval.Ask(r, os.Stdin, os.Stdout)
	return err
}
