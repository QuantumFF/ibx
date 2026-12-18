package secrets

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"

	"github.com/QuantumFF/ibx/internal/keyring"
	"github.com/QuantumFF/ibx/internal/settings"
	"github.com/QuantumFF/ibx/internal/terminal"
)

func Keyring(name string) keyring.Keyring {
	return keyring.Open(name + " Project Secrets")
}

type Store struct {
	Keyring keyring.Keyring
	Project string
}

func (s Store) key(name string) string {
	return s.Project + "/" + name
}

func (s Store) Get(name string) (value string, found bool, err error) {
	return s.Keyring.Get(s.key(name))
}

func (s Store) Set(name, value string) error {
	if err := validName(name); err != nil {
		return err
	}
	if value == "" {
		return fmt.Errorf("the Project Secret %s needs a value", name)
	}
	return s.Keyring.Set(s.key(name), value)
}

func validName(name string) error {
	if !settings.SecretName.MatchString(name) {
		return fmt.Errorf("%q is not a Project Secret name; use letters, digits and _, not starting with a digit, as for an environment variable", name)
	}
	return nil
}

func (s Store) Delete(name string) (found bool, err error) {
	return s.Keyring.Delete(s.key(name))
}

type Listed struct {
	Name     string
	Commands []string
	Saved    bool
}

func (s Store) List(st settings.Settings) ([]Listed, error) {
	commands := map[string][]string{}
	for command, c := range st.Commands {
		for _, name := range c.Secrets {
			commands[name] = append(commands[name], command)
		}
	}
	var list []Listed
	for _, name := range slices.Sorted(maps.Keys(commands)) {
		_, saved, err := s.Get(name)
		if err != nil {
			return nil, err
		}
		list = append(list, Listed{Name: name, Commands: slices.Sorted(slices.Values(commands[name])), Saved: saved})
	}
	return list, nil
}

type Need struct {
	Store  Store
	Names  []string
	Prompt *terminal.Prompt
}

func Gather(n Need) (map[string]string, error) {
	values := map[string]string{}
	told := false
	for _, name := range n.Names {
		value, found, err := n.Store.Get(name)
		switch {
		case found:
			values[name] = value
			continue
		case err != nil && !errors.Is(err, keyring.ErrUnavailable):
			return nil, err
		case n.Prompt == nil && err != nil:
			return nil, fmt.Errorf("the command needs the Project Secret %s, and ibx can't keep it, because %v, so ibx asks for it each time. Ask your person to run this command themselves in an interactive terminal", name, err)
		case n.Prompt == nil:
			return nil, fmt.Errorf("the command needs the Project Secret %s, which isn't saved. Ask your person to run `ibx secret set %[1]s` in an interactive terminal inside the Checkout", name)
		case err != nil && !told:
			told = true
			if err := n.Prompt.Say(fmt.Sprintf("The command needs Project Secrets, and ibx can't keep them, because %v, so ibx asks for them each time and never saves them in a file.", err)); err != nil {
				return nil, err
			}
		}
		value, err = n.Prompt.Secret(fmt.Sprintf("Value of the Project Secret %s: ", name))
		if err != nil {
			return nil, err
		}
		values[name] = value
		if _, _, unavailable := n.Store.Get(name); unavailable != nil {
			continue
		}
		if err := n.Store.Set(name, value); err != nil {
			return nil, err
		}
		if err := n.Prompt.Say(fmt.Sprintf("Saved the Project Secret %s in your keyring for every Checkout of the Project; `ibx secret delete %[1]s` deletes it.", name)); err != nil {
			return nil, err
		}
	}
	return values, nil
}

func SetFromTerminal(s Store, name string, in io.Reader, out io.Writer) error {
	if err := validName(name); err != nil {
		return err
	}
	if _, _, unavailable := s.Get(name); unavailable != nil {
		return fmt.Errorf("ibx can't keep Project Secrets, because %w, so ibx asks for it each time a Run needs it and never saves it in a file", unavailable)
	}
	f, ok := in.(*os.File)
	if !ok || !terminal.Is(f) {
		return fmt.Errorf("only a person can set a Project Secret; ask your person to run `ibx secret set %s` in an interactive terminal inside the Checkout", name)
	}
	p := terminal.NewPrompt(in, out)
	value, err := p.Secret(fmt.Sprintf("Value of the Project Secret %s: ", name))
	if err != nil {
		return err
	}
	if err := s.Set(name, value); err != nil {
		return err
	}
	return p.Say(fmt.Sprintf("Saved the Project Secret %s in your keyring for every Checkout of the Project %s. Runs get it only on Machines that `ibx permission allow` allows, and only for commands whose settings name it under `secrets`.", name, s.Project))
}

func Forget(s Store, name string) (string, error) {
	found, err := s.Delete(name)
	switch {
	case err != nil:
		return "", err
	case !found:
		return fmt.Sprintf("The keyring holds no Project Secret %s for the Project %s.", name, s.Project), nil
	}
	return fmt.Sprintf("Deleted the Project Secret %s of the Project %s from your keyring.", name, s.Project), nil
}
