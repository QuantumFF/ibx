package sudo

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/machine"

	"github.com/QuantumFF/ibx/internal/keyring"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/terminal"
)

const (
	notInstalled = 127
	tries        = 3
)

func Keyring(name string) keyring.Keyring {
	return keyring.Open(name + " sudo password")
}

func NeedsPassword(m remote.Machine) (bool, error) {
	cmd := m.Command("sudo -n true")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return false, nil
	case errors.As(err, &exit) && exit.ExitCode() == notInstalled:
		return false, nil
	case errors.As(err, &exit) && exit.ExitCode() != 255:
		return true, nil
	}
	return false, m.Failure(err, stderr.String())
}

func works(m remote.Machine, password string) (bool, error) {
	cmd := m.Command("sudo -k; sudo -S -p '' -v")
	cmd.Stdin = strings.NewReader(password + "\n")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &exit) && exit.ExitCode() != 255:
		return false, nil
	}
	return false, m.Failure(err, stderr.String())
}

const notSaved = "Not saved; ibx asks for it again next time."

func intro(machine string, unavailable error) string {
	said := fmt.Sprintf("The approved sudo commands on %s need your sudo password there.", machine)
	if unavailable != nil {
		return said + fmt.Sprintf(" ibx can't keep it, because %v, so ibx asks for it each time and never saves it in a file.", unavailable)
	}
	return said + fmt.Sprintf(" ibx saves it in your keyring unless you say no, so later approved sudo commands on %s don't ask again. While the keyring is unlocked, any program running as you can read it, agents included. ibx uses it only for sudo commands a person approved.", machine)
}

func keep(kr keyring.Keyring, machine, password string) string {
	if err := kr.Set(machine, password); err != nil {
		return fmt.Sprintf("Not saved, because the keyring refused it (%v); ibx asks for it again next time.", err)
	}
	return fmt.Sprintf("Saved in your keyring. `ibx sudo forget %s` deletes it.", machine)
}

func Ask(p *terminal.Prompt, kr keyring.Keyring, m remote.Machine) (string, error) {
	_, _, unavailable := kr.Get(m.Name)
	if err := p.Say(intro(m.Name, unavailable)); err != nil {
		return "", err
	}
	password, err := askUntilItWorks(p, m)
	if err != nil || unavailable != nil {
		return password, err
	}
	answer, err := p.Line("Save it in your keyring? [Y/n] ")
	if err != nil {
		return "", err
	}
	if a := strings.ToLower(strings.TrimSpace(answer)); a == "n" || a == "no" {
		return password, p.Say(notSaved)
	}
	return password, p.Say(keep(kr, m.Name, password))
}

func askUntilItWorks(p *terminal.Prompt, m remote.Machine) (string, error) {
	for range tries {
		password, err := p.Secret(fmt.Sprintf("sudo password on %s: ", m.Name))
		if err != nil {
			return "", err
		}
		ok, err := works(m, password)
		if err != nil || ok {
			return password, err
		}
		if err := p.Say(fmt.Sprintf("That password didn't work for sudo on %s.", m.Name)); err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("no password worked for sudo on %s after %d tries", m.Name, tries)
}

func Forget(kr keyring.Keyring, machine string) (string, error) {
	found, err := kr.Delete(machine)
	switch {
	case err != nil:
		return "", err
	case !found:
		return fmt.Sprintf("The keyring holds no sudo password for %s.", machine), nil
	}
	return fmt.Sprintf("Deleted the sudo password for %s from your keyring.", machine), nil
}

func SavePassword(d dirs.Dirs, name string, in io.Reader, out io.Writer) error {
	f, ok := in.(*os.File)
	if !ok || !terminal.Is(f) {
		return errors.New("ibx sudo password asks a person, so it runs only in an interactive terminal")
	}
	machines, err := machine.Pool(d)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(machines, func(m remote.Machine) bool { return m.Name == name && !m.Here })
	if i < 0 {
		return fmt.Errorf("%s is not a Machine in the Pool; `ibx machine list` names them", name)
	}
	kr := Keyring(d.Keyring)
	if _, _, unavailable := kr.Get(name); unavailable != nil {
		return fmt.Errorf("ibx can't keep the sudo password for %s, because %w, so ibx asks for it each time a Run needs it", name, unavailable)
	}
	_, err = Ask(terminal.NewPrompt(in, out), kr, machines[i])
	return err
}
