package run

import (
	"errors"
	"maps"
	"os"

	"github.com/QuantumFF/ibx/internal/permission"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/secrets"
	"github.com/QuantumFF/ibx/internal/terminal"
)

func (r *remoteRun) gatherSecrets() error {
	if len(r.command.Secrets) == 0 || len(r.secrets) > 0 {
		return nil
	}
	need := secrets.Need{
		Store: secrets.Store{Keyring: secrets.Keyring(r.req.Dirs.Keyring), Project: r.checkout.ProjectID},
		Names: r.command.Secrets,
	}
	if terminal.Is(os.Stdin) {
		need.Prompt = terminal.NewPrompt(os.Stdin, r.stderr)
	}
	values, err := secrets.Gather(need)
	if err != nil {
		return err
	}
	maps.Copy(r.secrets, values)
	return nil
}

func (r *remoteRun) allowedOn(m remote.Machine) bool {
	if m.Here {
		return true
	}
	allowed, err := permission.Open(r.req.Dirs.State).Allowed(r.checkout.ProjectID, m.Name)
	return err == nil && allowed
}

func hideEntry(e runlog.Entry, values map[string]string) runlog.Entry {
	if len(values) == 0 {
		return e
	}
	e.Command = secrets.Hide(e.Command, values)
	e.Reason = secrets.Hide(e.Reason, values)
	e.Error = secrets.Hide(e.Error, values)
	return e
}

func hideError(err error, values map[string]string) error {
	if len(values) == 0 {
		return err
	}
	return errors.New(secrets.Hide(err.Error(), values))
}
