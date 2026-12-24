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
	"github.com/QuantumFF/ibx/internal/chooser"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/known"
	"github.com/QuantumFF/ibx/internal/machine"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/permission"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/rejoin"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/report"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/session"
	"github.com/QuantumFF/ibx/internal/settings"
	"github.com/QuantumFF/ibx/internal/setup"
	"github.com/QuantumFF/ibx/internal/terminal"
	"github.com/QuantumFF/ibx/internal/withheld"
)

type Request struct {
	Command   string
	Dir       string
	Agent     string
	Sandboxed bool
	Port      int
	Dirs      dirs.Dirs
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
		Session: session.Of(os.Getenv),
	}
	values := map[string]string{}
	defer func() {
		entry.End = time.Now()
		logged := code
		if err != nil {
			logged = report.IBXFailure
			err = hideError(err, values)
			entry.Error = err.Error()
		}
		entry.ExitCode = &logged
		if logErr := runlog.Append(req.Dirs.State, hideEntry(entry, values)); logErr != nil {
			report.Say("the Run went unlogged: " + logErr.Error())
		}
	}()
	return execute(req, &entry, values, stdout, stderr)
}

func execute(req Request, entry *runlog.Entry, values map[string]string, stdout, stderr io.Writer) (int, error) {
	checkout, err := project.Find(req.Dir)
	if errors.Is(err, project.ErrNotACheckout) {
		entry.Kind = runlog.KindLocal
		entry.Reason = "not inside a git repository"
		if req.Sandboxed {
			return 0, handBack(req, entry.Reason)
		}
		report.Say(req.Dir + " is not inside a git repository, so this command ran here")
		return local(req, stdout, stderr)
	}
	if err != nil {
		return 0, err
	}
	entry.Checkout = checkout.Root
	entry.Project = checkout.ProjectID
	if err := known.Remember(req.Dirs.State, checkout); err != nil {
		report.Say("the dashboard won't list this Checkout: " + err.Error())
	}
	loaded, err := settings.Load(checkout, req.Dirs.Config)
	if err != nil {
		return 0, err
	}
	same := rejoin.Request{Checkout: checkout.Root, Dir: checkout.Subfolder, Command: req.Command}
	pool, err := machine.Pool(req.Dirs)
	if err != nil {
		return 0, err
	}
	scripts, err := setup.Scripts(checkout, loaded.Settings.Setup, req.Dirs.Config, checkoutsync.MirrorPath(req.Dirs.Mirrors, checkout))
	if err != nil {
		return 0, err
	}
	entry.Timing = &runlog.Timing{}
	command := loaded.Settings.ForCommand(req.Command)
	earlier, err := runlog.Read(req.Dirs.State, runlog.Filter{Project: checkout.ProjectID, Command: req.Command})
	if err != nil {
		return 0, err
	}
	est := estimateNeeds(loaded.Settings, req.Command, earlier)
	r := &remoteRun{short: est.short, secrets: values, command: command, scripts: scripts, id: entry.Run, req: req, entry: entry, checkout: checkout, same: same, returned: loaded.Settings.Returned, withheld: loaded.Settings.Withheld, stdout: stdout, stderr: stderr,
		repeatable: loaded.Settings.Repeatable(req.Command),
		waitLimit:  loaded.Settings.Wait(),
		needs:      chooser.Needs{OS: loaded.Settings.OS, Arch: loaded.Settings.Arch, Memory: est.memory, Short: est.short != "", Permission: command.NeedsPermission()}}
	if code, rejoined, err := r.rejoin(pool); rejoined || err != nil {
		return code, err
	}
	return r.fresh(pool)
}

type remoteRun struct {
	command    settings.Command
	short      string
	secrets    map[string]string
	id         string
	req        Request
	entry      *runlog.Entry
	checkout   project.Checkout
	same       rejoin.Request
	returned   []string
	withheld   []string
	needs      chooser.Needs
	scripts    []setup.Script
	needed     []setup.Script
	repeatable bool
	waitLimit  time.Duration

	leftOut           map[string]chooser.Machine
	copyFailedOn      string
	othersUnreachable bool

	stdout io.Writer
	stderr io.Writer
}

func (r *remoteRun) install(m remote.Machine) (helper.Helper, error) {
	step := time.Now()
	h, err := install(m, r.req.Dirs)
	r.entry.Timing.Connect = runlog.Since(step)
	return h, err
}

func (r *remoteRun) target(m remote.Machine, h helper.Helper) (checkoutsync.Target, error) {
	d := r.req.Dirs
	if m.Here {
		return checkoutsync.Target{Machine: m, Checkout: r.checkout, Mirror: r.checkout.Root, State: d.State, Withheld: withheld.Rules{Patterns: r.withheld}, WithheldAllowed: true}, nil
	}
	allowed, err := permission.Open(d.State).Allowed(r.checkout.ProjectID, m.Name)
	if err != nil {
		return checkoutsync.Target{}, err
	}
	return checkoutsync.Target{
		Machine: m, Helper: h.Path, Checkout: r.checkout, Mirrors: d.Mirrors, Mirror: checkoutsync.MirrorPath(d.Mirrors, r.checkout), State: d.State,
		Withheld: withheld.Rules{Patterns: r.withheld}, WithheldAllowed: allowed,
	}, nil
}

func (r *remoteRun) rejoin(pool []remote.Machine) (int, bool, error) {
	rec, found, err := rejoin.Find(r.req.Dirs.State, r.same)
	if err != nil || !found {
		return 0, false, err
	}
	i := slices.IndexFunc(pool, func(m remote.Machine) bool { return m.Name == rec.Machine })
	if i < 0 {
		return 0, false, nil
	}
	m := pool[i]
	if m.Here && r.req.Sandboxed {
		return 0, false, nil
	}
	h, err := r.install(m)
	if err != nil {
		return 0, false, err
	}
	if r.discardLost(m, h) {
		return 0, false, nil
	}
	target, err := r.target(m, h)
	if err != nil {
		return 0, false, err
	}
	files, err := checkoutsync.Fingerprint(target)
	if err != nil || files != rec.Files {
		return 0, false, err
	}
	r.entry.Run = rec.Run
	r.entry.Machine = m.Name
	r.entry.Reason = "Rejoined the Run already there, which the same command started with the same files"
	r.entry.Rejoined = true
	if terminal.Is(os.Stdin) {
		defer stopOnInterrupt(h, rec.Run)()
	}
	result, found, err := h.Rejoin(rec.Run, r.stdout, r.stderr)
	var lostContact *helper.LostError
	if errors.As(err, &lostContact) {
		code, err := r.lost(pool, m, target, lostContact)
		return code, true, err
	}
	if err != nil {
		return 0, true, err
	}
	if !found {
		r.entry.Run, r.entry.Rejoined = r.id, false
		return 0, false, rejoin.Forget(r.req.Dirs.State, r.same, rec.Run)
	}
	if result.Ending == helper.Moved {
		code, err := r.moved(pool, m, h, target, result)
		return code, true, err
	}
	report.Say("Rejoined the Run " + rec.Run + " on " + m.Name + ", which the same command started with the same files")
	code, err := r.finish(m, target, result)
	return code, true, err
}

func (r *remoteRun) fresh(pool []remote.Machine) (int, error) {
	if err := r.gatherSecrets(); err != nil {
		return 0, err
	}
	m, h, held, err := r.choose(pool)
	if err != nil {
		return 0, err
	}
	switch {
	case r.copyFailedOn != "" && !r.othersUnreachable:
		report.Say(fmt.Sprintf("the copy to %s failed before the command started, so the Run went to %s", r.copyFailedOn, m.Name))
	case r.copyFailedOn == "" && r.entry.Repeats != "":
		report.Say(fmt.Sprintf("started the Repeatable Run again on %s as the Run %s", m.Name, r.entry.Run))
	}
	if m.Here {
		return r.here(pool, m, h, held)
	}
	starting := false
	defer func() {
		if !starting {
			held.release()
		}
	}()
	target, err := r.target(m, h)
	if err != nil {
		return 0, err
	}
	gone, err := mirrors.Remember(r.req.Dirs.State, m.Name, mirrors.Sent{Checkout: r.checkout.Root, Mirror: target.Mirror})
	if err != nil {
		return 0, err
	}
	files, err := checkoutsync.Fingerprint(target)
	if err != nil {
		return 0, err
	}
	pushed, err := r.push(target)
	var uncopied *checkoutsync.CopyError
	if errors.As(err, &uncopied) {
		r.rememberStall(m, uncopied)
		starting = true
		releaseSoon(held.release)
		return r.copyFailed(pool, m, err)
	}
	if err != nil {
		return 0, err
	}
	gitDir, err := filepath.Rel(r.checkout.Root, r.checkout.GitDir)
	if err != nil {
		return 0, err
	}
	start := helper.Request{
		Dir:      path.Join(r.checkout.Root, r.checkout.Subfolder),
		Command:  r.req.Command,
		Mirrors:  r.req.Dirs.Mirrors,
		Checkout: r.checkout.Root,
		GitDir:   filepath.ToSlash(gitDir),
		Mirrored: []string{r.checkout.Root, r.checkout.CommonDir},
		Mirror:   target.Mirror,
		Uses:     target.Uses(),
		Helpers:  r.req.Dirs.Helpers,
		From:     r.entry.Sender,

		Repeatable: r.repeatable,
	}
	if err := r.setUp(m, h, start); err != nil {
		return 0, err
	}
	start.Secrets = r.secrets
	id := r.entry.Run
	if err := rejoin.Remember(r.req.Dirs.State, r.same, rejoin.Record{Run: id, Machine: m.Name, Files: files}); err != nil {
		return 0, err
	}
	if r.req.Port != 0 {
		f, err := openForward(m, r.req.Port)
		if err != nil {
			return 0, err
		}
		defer f.close()
	}
	if terminal.Is(os.Stdin) {
		defer stopOnInterrupt(h, id)()
	}
	held.end()
	starting = true
	step := time.Now()
	start.Run, start.Gone, start.Reason = id, gone, r.entry.Reason
	result, err := h.Start(start, r.stdout, r.stderr)
	r.entry.Timing.Command = runlog.Since(step)
	var lostContact *helper.LostError
	if errors.As(err, &lostContact) {
		return r.lost(pool, m, target, lostContact)
	}
	if err != nil {
		return 0, err
	}
	if result.Ending == helper.Moved {
		return r.moved(pool, m, h, target, result)
	}
	if len(pushed.Withheld) > 0 {
		report.Say(withheldMessage(m.Name, r.checkout.Root, pushed.Withheld))
	}
	if result.Tidying != "" {
		report.Say("deleting old Mirrors on " + m.Name + ": " + result.Tidying)
	}
	if err := mirrors.Forget(r.req.Dirs.State, m.Name, result.Forgotten); err != nil {
		report.Say(err.Error())
	}
	return r.finish(m, target, result)
}

func (r *remoteRun) finish(m remote.Machine, target checkoutsync.Target, result helper.Result) (int, error) {
	id := r.entry.Run
	r.entry.Memory = result.PeakMemory
	switch result.Ending {
	case helper.Stopped:
		report.Say("the Run " + id + " was stopped with `ibx stop`")
		return result.ExitCode, r.forget()
	case helper.Unattended:
		report.Say(fmt.Sprintf("nobody was waiting for the Run %s for %s, so the Machine %s stopped it", id, result.UnattendedLimit, m.Name))
		return result.ExitCode, r.forget()
	}
	if m.Here {
		return result.ExitCode, r.forget()
	}
	step := time.Now()
	returned, err := checkoutsync.Pull(target, r.returned)
	r.entry.Timing.Return = runlog.Since(step)
	if err != nil {
		return 0, err
	}
	for _, message := range returned.Messages() {
		report.Say(message)
	}
	return result.ExitCode, r.forget()
}

func (r *remoteRun) forget() error {
	return rejoin.Forget(r.req.Dirs.State, r.same, r.entry.Run)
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

func sender() string {
	name, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return name
}

func handBack(req Request, reason string) error {
	return fmt.Errorf("ibx didn't run this command, because it has to run on this computer and ibx runs outside your sandbox. Run it again yourself so it stays in your sandbox:\nIBX_LOCAL='ibx handed it back, %s' %s", reason, req.Command)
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
