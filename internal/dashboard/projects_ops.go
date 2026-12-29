package dashboard

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/keyring"
	"github.com/QuantumFF/ibx/internal/known"
	"github.com/QuantumFF/ibx/internal/permission"
	"github.com/QuantumFF/ibx/internal/pool"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/secrets"
	"github.com/QuantumFF/ibx/internal/settings"
	"github.com/QuantumFF/ibx/internal/withheld"
)

type ProjectState struct {
	ID             string              `json:"id"`
	Checkouts      []CheckoutState     `json:"checkouts"`
	Secrets        []secrets.Listed    `json:"secrets"`
	SecretsProblem string              `json:"secrets_problem,omitempty"`
	Machines       []MachinePermission `json:"machines"`
}

type CheckoutState struct {
	Root     string   `json:"root"`
	Settings string   `json:"settings"`
	Exists   bool     `json:"exists"`
	Trust    string   `json:"trust"`
	Standing string   `json:"standing"`
	Problem  string   `json:"problem,omitempty"`
	Withheld []string `json:"withheld"`
}

type MachinePermission struct {
	Machine string    `json:"machine"`
	Allowed bool      `json:"allowed"`
	Given   time.Time `json:"given,omitzero"`
}

func (s *sender) Projects() ([]ProjectState, error) {
	projects, err := known.Projects(s.dirs.State)
	if err != nil {
		return nil, err
	}
	machines, err := pool.Load(s.dirs.Config)
	if err != nil {
		return nil, err
	}
	given, err := permission.Open(s.dirs.State).List()
	if err != nil {
		return nil, err
	}
	var states []ProjectState
	for _, p := range projects {
		state := ProjectState{ID: p.ID}
		needs := settings.Settings{Commands: map[string]settings.Command{}}
		for _, c := range p.Checkouts {
			checkout, loaded := s.checkoutState(c)
			state.Checkouts = append(state.Checkouts, checkout)
			for command, need := range loaded.Commands {
				merged := needs.Commands[command]
				for _, name := range need.Secrets {
					if !slices.Contains(merged.Secrets, name) {
						merged.Secrets = append(merged.Secrets, name)
					}
				}
				needs.Commands[command] = merged
			}
		}
		if state.Secrets, err = s.secrets(p.ID).List(needs); err != nil {
			state.SecretsProblem = keepingProblem(err).Error()
		}
		for _, m := range machines.Machines {
			permitted := MachinePermission{Machine: m.Name}
			for _, g := range given {
				if g.Project == p.ID && g.Machine == m.Name {
					permitted.Allowed, permitted.Given = true, g.Given
				}
			}
			state.Machines = append(state.Machines, permitted)
		}
		states = append(states, state)
	}
	return states, nil
}

func (s *sender) checkoutState(c project.Checkout) (CheckoutState, settings.Settings) {
	state := CheckoutState{Root: c.Root, Trust: settings.DescribeTrust(c, s.dirs.State)}
	if trust, err := settings.CheckTrust(c, s.dirs.State); err == nil {
		state.Standing = trust.String()
	}
	content, err := os.ReadFile(settings.ProjectFile(c))
	switch {
	case err == nil:
		state.Settings, state.Exists = string(content), true
	case !errors.Is(err, fs.ErrNotExist):
		state.Problem = err.Error()
	}
	loaded, err := settings.Load(c, s.dirs.Config)
	if err != nil {
		state.Problem = err.Error()
	}
	files, err := checkoutsync.WithheldFiles(c.Root, withheld.Rules{Patterns: loaded.Settings.Withheld})
	if err != nil && state.Problem == "" {
		state.Problem = err.Error()
	}
	state.Withheld = files
	return state, loaded.Settings
}

func (s *sender) secrets(projectID string) secrets.Store {
	return secrets.Store{Keyring: secrets.Keyring(s.dirs.Keyring), Project: projectID}
}

func keepingProblem(err error) error {
	if errors.Is(err, keyring.ErrUnavailable) {
		return fmt.Errorf("ibx can't keep Project Secrets, because %w, so ibx asks for them each time a Run needs them and never saves them in a file", err)
	}
	return err
}

func (s *sender) knownProject(id string) (known.Project, error) {
	return known.Find(s.dirs.State, id)
}

func (s *sender) SaveSettings(root string, content []byte) (string, error) {
	projects, err := known.Projects(s.dirs.State)
	if err != nil {
		return "", err
	}
	for _, p := range projects {
		for _, c := range p.Checkouts {
			if c.Root != root {
				continue
			}
			if err := settings.SaveProjectFile(c, s.dirs.State, content); err != nil {
				return "", fmt.Errorf("%s: %w", settings.ProjectFile(c), err)
			}
			return fmt.Sprintf("Saved %s.", settings.ProjectFile(c)), nil
		}
	}
	return "", fmt.Errorf("ibx doesn't know the Checkout %s on this Sender", root)
}

func (s *sender) SetSecret(projectID, name, value string) (string, error) {
	if _, err := s.knownProject(projectID); err != nil {
		return "", err
	}
	if err := s.secrets(projectID).Set(name, value); err != nil {
		return "", keepingProblem(err)
	}
	return fmt.Sprintf("Saved the Project Secret %s in your keyring for every Checkout of the Project %s. Runs get it only on Machines the Project is allowed on, and only for commands whose settings name it under `secrets`.", name, projectID), nil
}

func (s *sender) DeleteSecret(projectID, name string) (string, error) {
	if _, err := s.knownProject(projectID); err != nil {
		return "", err
	}
	message, err := secrets.Forget(s.secrets(projectID), name)
	return message, keepingProblem(err)
}

func (s *sender) Allow(projectID, machine string) (string, error) {
	if _, err := s.knownProject(projectID); err != nil {
		return "", err
	}
	p, err := pool.Load(s.dirs.Config)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(p.Machines, func(m pool.Machine) bool { return m.Name == machine }) {
		return "", fmt.Errorf("%s is not in the Pool", machine)
	}
	if err := permission.Open(s.dirs.State).Allow(projectID, machine, time.Now()); err != nil {
		return "", err
	}
	return fmt.Sprintf("Allowed the Project %s on the Machine %s.", projectID, machine), nil
}

func (s *sender) Withdraw(projectID, machine string) (string, error) {
	if _, err := s.knownProject(projectID); err != nil {
		return "", err
	}
	removed, err := checkoutsync.Withdraw(permission.Open(s.dirs.State), s.dirs.State, s.dirs.Helpers, projectID, machine)
	deleted := ""
	for _, r := range removed {
		deleted += fmt.Sprintf(" Deleted from %s: %s.", r.Mirror, strings.Join(r.Files, ", "))
	}
	if err != nil {
		return "", fmt.Errorf("%w.%s", err, deleted)
	}
	return fmt.Sprintf("Withdrew the permission of the Project %s on the Machine %s.%s", projectID, machine, deleted), nil
}
