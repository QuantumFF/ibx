package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/settings"
)

func projectCommand(action string) error {
	d, err := dirs.Resolve(version, os.Getenv)
	if err != nil {
		return err
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	c, err := project.Find(wd)
	if err != nil {
		return err
	}
	switch action {
	case "on":
		return turnOn(c, d)
	case "off":
		if err := settings.SetOn(c, d.State, false); err != nil {
			return err
		}
		fmt.Printf("Turned off Project %s.\n", c.ProjectID)
		return nil
	case "status":
		on, err := settings.IsOn(c, d.State)
		if err != nil {
			return err
		}
		state := "off"
		if on {
			state = "on"
		}
		fmt.Printf("Project %s is %s\n", c.ProjectID, state)
		fmt.Println(trustLine(c, d.State))
		return nil
	case "save":
		content, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		if err := settings.SaveProjectFile(c, d.State, content); err != nil {
			return fmt.Errorf("%s: %w", settings.ProjectFile(c), err)
		}
		fmt.Printf("Saved %s.\n", settings.ProjectFile(c))
		return nil
	}
	return errors.New(usage)
}

func turnOn(c project.Checkout, d dirs.Dirs) error {
	file := settings.ProjectFile(c)
	var saved string
	switch _, err := os.Stat(file); {
	case errors.Is(err, fs.ErrNotExist):
		suggestion := settings.Suggest(c.Root)
		if err := settings.SaveProjectFile(c, d.State, suggestion.Content); err != nil {
			return err
		}
		saved = fmt.Sprintf("Saved %s", file)
		if len(suggestion.From) > 0 {
			saved += " with settings suggested by " + strings.Join(suggestion.From, ", ")
		}
		saved += "."
	case err != nil:
		return err
	default:
		saved = fmt.Sprintf("Kept %s as it is.\n%s", file, trustLine(c, d.State))
	}
	if err := settings.SetOn(c, d.State, true); err != nil {
		return err
	}
	fmt.Printf("Turned on Project %s.\n%s\n\n", c.ProjectID, saved)
	fmt.Print(strings.ReplaceAll(strings.ReplaceAll(agentInstructions, "{file}", file), "{personal}", settings.PersonalFile(d.Config, c)))
	return nil
}

const agentInstructions = `Instructions for the agent

Set up the Project:

1. Read {file} and correct it for this Project. Each [commands."..."] table
   describes one command line, written exactly as you run it:
     heavy = true       ibx sends it to a Machine
     short = true       it finishes in seconds, so it skips the Queue
     repeatable = true  it is safe to run twice, so ibx may start it again on
                        another Machine if its own is lost
     withheld = [...]   Withheld Files it needs, such as ".env"
     secrets = [...]    Project Secrets it needs, by name
   "returned" lists ignored folders whose files come back after a Run, such as
   test reports. "withheld" adds file patterns that stay on this computer
   until your person allows them on a Machine; .env files always do.
2. Save your version through ibx, so that ibx trusts it on this computer:
     ibx project save < new-ibx.toml
   ibx checks the file and names any mistake. Settings that ibx didn't save,
   such as hand edits or ones from a pull, wait for your person's approval.
   "ibx approvals" lists what waits; tell your person to run the
   "ibx approve" command it shows in their own terminal.
3. Run "ibx settings" to see the settings and where each one came from.
4. Commit ibx.toml so that everyone working on the Project shares it.
   Personal changes go in {personal}, outside the repository.

Write a Setup Script when a Machine needs tools before it can run the
Project's commands. Work out the steps once; ibx replays them on each Machine
before its first Run there, again when a file named in replay_on changes, and
on every Machine your person adds later. Add it to ibx.toml:

  [setup]
  script = """
  curl -fsSL https://example.com/install.sh | sh
  pnpm install --frozen-lockfile
  """
  replay_on = ["pnpm-lock.yaml"]
  shared = ["node"]

The script runs with bash in the Checkout's folder on the Machine, and stops
at the first command that fails. Prefer installing into the home folder. Each
sudo command waits until your person approves its exact text with "ibx
approve", so the first Run after adding one fails with exit code 125 and
names the approval to ask for. Tools that several Projects use, such
as a language runtime, go in a shared Setup Script, which runs in the home
folder once on each Machine for every Project that lists its name under
"shared". Save one with:
  ibx setup share node < node-setup.sh
A shared script runs before the Project's own. If a script fails, ibx prints
its output and doesn't run the command; that Machine takes none of the
Project's Runs until you save a fixed script. "ibx setup retry" runs a failed
script again unchanged, such as after a network failure.

Call ibx directly when your agent has no Routing:

  ibx run '<command>'

Run it from anywhere inside the Checkout. ibx copies the Checkout to a
Machine, uncommitted files included, runs the command in the same subfolder,
streams its output, brings changed files back and exits with the command's
exit code. Exit code 125 with a last line that starts with "ibx: " means ibx
itself failed, not the command. Keep commands that change git state or use
your person's logins on this computer.
`

func trustLine(c project.Checkout, stateDir string) string {
	file := settings.ProjectFile(c)
	t, err := settings.CheckTrust(c, stateDir)
	switch {
	case err != nil:
		return fmt.Sprintf("%s: %v", file, err)
	case t == settings.NoProjectFile:
		return file + " does not exist"
	case t == settings.SavedThroughIBX:
		return file + " was saved by ibx on this Sender"
	case t == settings.Approved:
		return file + " was approved on this Sender"
	}
	return file + " was not saved by ibx on this Sender and waits for approval; list what waits with: ibx approvals"
}
