package run

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/machine"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/report"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/settings"
	"github.com/QuantumFF/ibx/internal/setup"
	"github.com/QuantumFF/ibx/internal/sudo"
	"github.com/QuantumFF/ibx/internal/terminal"
)

func (r *remoteRun) setupsFor(records map[string]helper.SetupRecord) ([]setup.Script, string) {
	var needed []setup.Script
	for _, s := range r.scripts {
		rec, found := records[s.Mark.Key]
		switch {
		case found && rec.Digest == s.Mark.Digest && rec.Status == helper.SetupFailed:
			return nil, fmt.Sprintf("%s failed there with exit code %d; %s, or run `ibx setup retry` to try it again", s.Name(), rec.ExitCode, s.HowToFix())
		case !found || rec.Digest != s.Mark.Digest || rec.Status != helper.SetupDone:
			needed = append(needed, s)
		}
	}
	return needed, ""
}

func (r *remoteRun) setUp(m remote.Machine, h helper.Helper, base helper.Request) error {
	if len(r.needed) == 0 {
		return nil
	}
	step := time.Now()
	defer func() { r.entry.Timing.Setup = runlog.Since(step) }()
	if err := settings.RequireTrusted(r.checkout, r.req.Dirs.State); err != nil {
		return fmt.Errorf("%s didn't run on %s, because %w", r.needed[0].Name(), m.Name, err)
	}
	sudos := make([][]string, len(r.needed))
	for i, s := range r.needed {
		commands, err := s.Sudo()
		if err != nil {
			return fmt.Errorf("%s didn't run on %s, because %w", s.Name(), m.Name, err)
		}
		sudos[i] = commands
	}
	password, err := r.sudoPassword(m, sudos)
	if err != nil {
		return err
	}
	for i, s := range r.needed {
		report.Say(fmt.Sprintf("running %s on %s, which hasn't run this version of it", s.Name(), m.Name))
		req := base
		usesSudo := len(sudos[i]) > 0
		command, err := s.Command(usesSudo)
		if err != nil {
			return fmt.Errorf("%s didn't run on %s, because %w", s.Name(), m.Name, err)
		}
		req.Run, req.Dir, req.Command, req.Setup, req.SetupFor = newID(), r.checkout.Root, command, &s.Mark, r.entry.Run
		if usesSudo {
			req.Password = password
		}
		var output bytes.Buffer
		result, err := h.Start(req, &output, &output)
		if err != nil {
			return err
		}
		if result.Ending != helper.Finished || result.ExitCode != 0 {
			return setupFailure(r.stderr, m.Name, s, result, output.Bytes())
		}
	}
	return nil
}

func (r *remoteRun) sudoPassword(m remote.Machine, sudos [][]string) (string, error) {
	var scripts []sudo.Script
	for i, s := range r.needed {
		if len(sudos[i]) > 0 {
			scripts = append(scripts, sudo.Script{Name: s.Name(), Commands: sudos[i]})
		}
	}
	if len(scripts) == 0 {
		return "", nil
	}
	need := sudo.Need{State: r.req.Dirs.State, Keyring: sudo.Keyring(r.req.Dirs.Keyring), Machine: m, Project: r.checkout.ProjectID, Scripts: scripts}
	if terminal.Is(os.Stdin) {
		need.Prompt = terminal.NewPrompt(os.Stdin, r.stderr)
	}
	return sudo.Prepare(need)
}

func setupFailure(stderr io.Writer, machine string, s setup.Script, result helper.Result, output []byte) error {
	if _, err := stderr.Write(output); err != nil {
		return err
	}
	how := fmt.Sprintf("failed with exit code %d", result.ExitCode)
	if result.Ending != helper.Finished {
		how = "was stopped before it finished"
	}
	return fmt.Errorf("%s %s on %s, so the command didn't run; the script's output is above. %s takes no Runs of this Project until the script succeeds there: %s, or run `ibx setup retry` to try it again",
		s.Name(), how, machine, machine, s.HowToFix())
}

func RetrySetups(d dirs.Dirs, dir string, out io.Writer) error {
	checkout, err := project.Find(dir)
	if err != nil {
		return err
	}
	loaded, err := settings.Load(checkout, d.Config)
	if err != nil {
		return err
	}
	scripts, err := setup.Scripts(checkout, loaded.Settings.Setup, d.Config, checkoutsync.MirrorPath(d.Mirrors, checkout))
	if err != nil {
		return err
	}
	if len(scripts) == 0 {
		_, err := fmt.Fprintln(out, "The Project has no Setup Script.")
		return err
	}
	keys := make([]string, len(scripts))
	for i, s := range scripts {
		keys[i] = s.Mark.Key
	}
	pool, err := machine.Pool(d)
	if err != nil {
		return err
	}
	var failed []string
	for _, m := range pool {
		if m.Here {
			continue
		}
		h, err := install(m, d)
		if err == nil {
			var result helper.RetryResult
			if result, err = h.RetrySetups(keys...); err == nil {
				_, err = fmt.Fprintf(out, "%s: %s\n", m.Name, retried(result.Cleared))
			}
		}
		if err != nil {
			failed = append(failed, m.Name+": "+err.Error())
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("some Machines weren't reached: %s", strings.Join(failed, "; "))
	}
	return nil
}

func retried(n int) string {
	switch n {
	case 0:
		return "no failed Setup Script"
	case 1:
		return "1 failed Setup Script runs again before the next Run"
	}
	return fmt.Sprintf("%d failed Setup Scripts run again before the next Run", n)
}
