package run

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/permission"
	"github.com/QuantumFF/ibx/internal/pool"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/report"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/settings"
	"github.com/QuantumFF/ibx/internal/terminal"
	"github.com/QuantumFF/ibx/internal/withheld"
)

type Request struct {
	Command string
	Dir     string
	Agent   string
	Port    int
	Dirs    dirs.Dirs
}

func Execute(req Request, stdout, stderr io.Writer) (code int, err error) {
	entry := runlog.Entry{
		Kind:    runlog.KindRun,
		Run:     newID(),
		Start:   time.Now(),
		Command: req.Command,
		Dir:     req.Dir,
		Sender:  sender(),
		Agent:   req.Agent,
	}
	defer func() {
		entry.End = time.Now()
		logged := code
		if err != nil {
			logged = report.IBXFailure
			entry.Error = err.Error()
		}
		entry.ExitCode = &logged
		if logErr := runlog.Append(req.Dirs.State, entry); logErr != nil {
			report.Say("the Run went unlogged: " + logErr.Error())
		}
	}()
	return execute(req, &entry, stdout, stderr)
}

func execute(req Request, entry *runlog.Entry, stdout, stderr io.Writer) (int, error) {
	checkout, err := project.Find(req.Dir)
	if errors.Is(err, project.ErrNotACheckout) {
		entry.Kind = runlog.KindLocal
		entry.Reason = "not inside a git repository"
		report.Say(req.Dir + " is not inside a git repository, so this command ran here")
		return local(req, stdout, stderr)
	}
	if err != nil {
		return 0, err
	}
	entry.Checkout = checkout.Root
	entry.Project = checkout.ProjectID
	m, reason, err := choose(req.Dirs)
	if err != nil {
		return 0, err
	}
	entry.Machine = m.Name
	entry.Reason = reason
	h, err := install(m, req.Dirs)
	if err != nil {
		return 0, err
	}
	loaded, err := settings.Load(checkout, req.Dirs.Config)
	if err != nil {
		return 0, err
	}
	mirror := checkoutsync.MirrorPath(req.Dirs.Mirrors, checkout)
	gone, err := mirrors.Remember(req.Dirs.State, m.Name, mirrors.Sent{Checkout: checkout.Root, Mirror: mirror})
	if err != nil {
		return 0, err
	}
	allowed, err := permission.Open(req.Dirs.State).Allowed(checkout.ProjectID, m.Name)
	if err != nil {
		return 0, err
	}
	target := checkoutsync.Target{
		Machine: m, Helper: h.Path, Checkout: checkout, Mirrors: req.Dirs.Mirrors, Mirror: mirror, State: req.Dirs.State,
		Withheld: withheld.Rules{Patterns: loaded.Settings.Withheld}, WithheldAllowed: allowed,
	}
	pushed, err := checkoutsync.Push(target)
	if err != nil {
		return 0, err
	}
	gitDir, err := filepath.Rel(checkout.Root, checkout.GitDir)
	if err != nil {
		return 0, err
	}
	id := entry.Run
	if req.Port != 0 {
		f, err := openForward(m, req.Port)
		if err != nil {
			return 0, err
		}
		defer f.close()
	}
	if terminal.Is(os.Stdin) {
		defer stopOnInterrupt(h, id)()
	}
	result, err := h.Start(helper.Request{
		Run:      id,
		Part:     0,
		Dir:      path.Join(checkout.Root, checkout.Subfolder),
		Command:  req.Command,
		Mirrors:  req.Dirs.Mirrors,
		Checkout: checkout.Root,
		GitDir:   filepath.ToSlash(gitDir),
		Mirrored: []string{checkout.Root, checkout.CommonDir},
		Mirror:   mirror,
		Uses:     target.Uses(),
		Gone:     gone,
		Helpers:  req.Dirs.Helpers,
	}, stdout, stderr)
	if err != nil {
		return 0, err
	}
	if len(pushed.Withheld) > 0 {
		report.Say(withheldMessage(m.Name, checkout.Root, pushed.Withheld))
	}
	if result.Tidying != "" {
		report.Say("deleting old Mirrors on " + m.Name + ": " + result.Tidying)
	}
	if err := mirrors.Forget(req.Dirs.State, m.Name, result.Forgotten); err != nil {
		report.Say(err.Error())
	}
	switch result.Ending {
	case helper.Stopped:
		report.Say("the Run " + id + " was stopped with `ibx stop`")
		return result.ExitCode, nil
	case helper.Unattended:
		report.Say(fmt.Sprintf("nobody was waiting for the Run %s for %s, so the Machine %s stopped it", id, result.UnattendedLimit, m.Name))
		return result.ExitCode, nil
	}
	returned, err := checkoutsync.Pull(target, loaded.Settings.Returned)
	if err != nil {
		return 0, err
	}
	for _, message := range returned.Messages() {
		report.Say(message)
	}
	return result.ExitCode, nil
}

func withheldMessage(machine, root string, files []string) string {
	return fmt.Sprintf("the Machine %s didn't get these Withheld Files: %s. If the command needs them, ask your person to run `ibx permission allow %s` in a terminal inside %s; that gives this Project's Withheld Files and Project Secrets to %s.",
		machine, strings.Join(slices.Sorted(slices.Values(files)), ", "), machine, root, machine)
}

func install(m remote.Machine, d dirs.Dirs) (helper.Helper, error) {
	path, err := helper.Install(m, d.Helpers)
	if err != nil {
		return helper.Helper{}, err
	}
	return helper.Helper{Machine: m, Path: path, State: d.Machine}, nil
}

func choose(d dirs.Dirs) (remote.Machine, string, error) {
	machines, err := machines(d)
	if err != nil {
		return remote.Machine{}, "", err
	}
	if len(machines) == 1 {
		return machines[0], "the only Machine in the Pool", nil
	}
	return machines[0], "the first Machine in the Pool", nil
}

func sender() string {
	name, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return name
}

func machines(d dirs.Dirs) ([]remote.Machine, error) {
	p, err := pool.Load(d.Config)
	if err != nil {
		return nil, err
	}
	if len(p.Machines) == 0 {
		return nil, errors.New("the Pool has no Machines yet; add one with `ibx machine add NAME`")
	}
	machines := make([]remote.Machine, len(p.Machines))
	for i, m := range p.Machines {
		machines[i] = remote.Machine{Name: m.Name}
	}
	return machines, nil
}

func local(req Request, stdout, stderr io.Writer) (int, error) {
	cmd := exec.Command("bash", "-c", req.Command)
	cmd.Dir = req.Dir
	cmd.Stdin = os.Stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	code, err := helper.ExitCode(cmd.Run())
	if err != nil {
		return 0, fmt.Errorf("running the command here: %w", err)
	}
	return code, nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
