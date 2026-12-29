package machine

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/lost"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/permission"
	"github.com/QuantumFF/ibx/internal/pool"
	"github.com/QuantumFF/ibx/internal/readings"
	"github.com/QuantumFF/ibx/internal/rejoin"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/silence"
	"github.com/QuantumFF/ibx/internal/stalls"
)

var requiredTools = []string{"bash", "rsync", "base64"}

const toolMissing = "missing"

type Tool struct {
	Name  string
	Found bool
}

type Report struct {
	Name     string
	System   string
	Tools    []Tool
	Disk     readings.Disk
	Memory   readings.Memory
	Problems []string
	plan     helper.Plan
	dirs     dirs.Dirs
}

type TestResult struct {
	Command string
	Output  string
}

func Check(d dirs.Dirs, name string) (Report, error) {
	if err := pool.CheckName(name); err != nil {
		return Report{}, err
	}
	m := remote.Machine{Name: name, Sockets: d.Sockets}
	r := Report{Name: name, dirs: d}
	plan, err := helper.PlanInstall(m, d.Helpers)
	var unsupported *helper.UnsupportedError
	switch {
	case errors.As(err, &unsupported):
		r.Problems = append(r.Problems, unsupported.Error())
	case err != nil:
		return Report{}, fmt.Errorf("%w; ibx didn't add it", err)
	}
	r.plan, r.System = plan, plan.System
	var script strings.Builder
	for _, t := range requiredTools {
		fmt.Fprintf(&script, "command -v %s >/dev/null 2>&1 || echo %s %s; ", t, toolMissing, t)
	}
	script.WriteString(readings.ShellScript(d.Machine, d.Mirrors))
	out, err := m.Run(script.String(), nil)
	if err != nil {
		return Report{}, fmt.Errorf("checking the Machine %s: %w; ibx didn't add it", name, err)
	}
	var missing []string
	for line := range strings.Lines(out) {
		if tool, ok := strings.CutPrefix(strings.TrimSpace(line), toolMissing+" "); ok {
			missing = append(missing, tool)
		}
	}
	for _, t := range requiredTools {
		found := !slices.Contains(missing, t)
		r.Tools = append(r.Tools, Tool{Name: t, Found: found})
		if !found {
			r.Problems = append(r.Problems, t+" is missing on "+name+"; install it with the Machine's package manager")
		}
	}
	if r.Disk, r.Memory, err = readings.ParseShell(out); err != nil {
		return Report{}, fmt.Errorf("reading the disk and memory of %s: %w", name, err)
	}
	if plan.Size > 0 && !plan.Present && r.Disk.Free < uint64(plan.Size)*2 {
		r.Problems = append(r.Problems, fmt.Sprintf("%s has %s free, too little for the helper", name, size(r.Disk.Free)))
	}
	return r, nil
}

func (r Report) Ready() error {
	if len(r.Problems) == 0 {
		return nil
	}
	return fmt.Errorf("ibx can't add %s: %s", r.Name, strings.Join(r.Problems, "; "))
}

type Install struct {
	Helper  string
	Size    int64
	Present bool
	Mirrors string
	Records string
}

func (r Report) Install() Install {
	return Install{Helper: r.plan.Path, Size: r.plan.Size, Present: r.plan.Present, Mirrors: r.dirs.Mirrors, Records: r.dirs.Machine}
}

func (r Report) Describe() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Connected to %s over SSH: %s\n", r.Name, r.System)
	var tools []string
	for _, t := range r.Tools {
		state := "found"
		if !t.Found {
			state = "missing"
		}
		tools = append(tools, t.Name+" "+state)
	}
	fmt.Fprintf(&b, "Tools: %s\n", strings.Join(tools, ", "))
	fmt.Fprintf(&b, "Disk: %s free of %s where Mirrors go\n", size(r.Disk.Free), size(r.Disk.Total))
	fmt.Fprintf(&b, "Memory: %s available of %s\n", size(r.Memory.Available), size(r.Memory.Total))
	for _, p := range r.Problems {
		fmt.Fprintf(&b, "Problem: %s\n", p)
	}
	if len(r.Problems) > 0 {
		return b.String()
	}
	b.WriteString("ibx will install:\n")
	i := r.Install()
	if i.Present {
		fmt.Fprintf(&b, "  nothing new for the helper, which is already at %s\n", i.Helper)
	} else {
		fmt.Fprintf(&b, "  the helper, %s, at %s\n", size(uint64(i.Size)), i.Helper)
	}
	fmt.Fprintf(&b, "  Mirrors in %s and Run records in %s, as Runs need them\n", i.Mirrors, i.Records)
	return b.String()
}

func (r Report) Decline() {
	r.machine().Disconnect()
}

func (r Report) machine() remote.Machine {
	return remote.Machine{Name: r.Name, Sockets: r.dirs.Sockets}
}

func Add(r Report) (TestResult, error) {
	if err := r.Ready(); err != nil {
		return TestResult{}, err
	}
	if err := r.plan.Install(); err != nil {
		return TestResult{}, fmt.Errorf("installing the helper on %s: %w; ibx didn't add it", r.Name, err)
	}
	result, err := test(r)
	if err != nil {
		if !r.plan.Present {
			_, _ = r.machine().Run("rm -f "+remote.Quote(r.plan.Path), nil)
		}
		return result, fmt.Errorf("the test command on %s failed, so ibx didn't add it: %w", r.Name, err)
	}
	if _, err := pool.Add(r.dirs.Config, r.Name); err != nil {
		return result, err
	}
	return result, nil
}

func test(r Report) (TestResult, error) {
	m := r.machine()
	h := helper.Helper{Machine: m, Path: r.plan.Path, State: r.dirs.Machine}
	if _, err := h.Runs(); err != nil {
		return TestResult{}, err
	}
	result := TestResult{Command: "ibx version"}
	out, err := m.Run("exec "+remote.Quote(r.plan.Path)+" version", nil)
	result.Output = strings.TrimSpace(out)
	return result, err
}

func Pool(d dirs.Dirs) ([]remote.Machine, error) {
	p, err := pool.Load(d.Config)
	if err != nil {
		return nil, err
	}
	sender := remote.Sender()
	machines := make([]remote.Machine, 0, len(p.Machines)+1)
	for _, m := range p.Machines {
		if m.Name != sender.Name {
			machines = append(machines, remote.Machine{Name: m.Name, Sockets: d.Sockets})
		}
	}
	return append(machines, sender), nil
}

func Remove(d dirs.Dirs, name string) error {
	if err := mustBeAdded(d, name); err != nil {
		return err
	}
	m := remote.Machine{Name: name, Sockets: d.Sockets}
	if err := removeFromMachine(m, d); err != nil {
		return fmt.Errorf("%w; `ibx machine remove --forget %s` takes it out of the Pool and leaves its Mirrors and helper there", err, name)
	}
	return Forget(d, name)
}

func removeFromMachine(m remote.Machine, d dirs.Dirs) error {
	path, err := helper.Install(m, d.Helpers)
	if err != nil {
		return err
	}
	runs, err := helper.Helper{Machine: m, Path: path, State: d.Machine}.Runs()
	if err != nil {
		return err
	}
	var going []string
	for _, run := range runs {
		if !run.Finished {
			going = append(going, run.Run)
		}
	}
	if len(going) > 0 {
		return fmt.Errorf("the Machine %s has Runs going (%s); wait for them or stop them with `ibx stop RUN`, then remove it again", m.Name, strings.Join(going, ", "))
	}
	if _, err := m.Run(deleteScript(d), nil); err != nil {
		return fmt.Errorf("deleting ibx's files on %s: %w", m.Name, err)
	}
	return nil
}

func deleteScript(d dirs.Dirs) string {
	mirrorsDir := remote.Quote(d.Mirrors)
	state := d.Machine
	targets := []string{mirrorsDir, remote.Quote(d.Helpers)}
	for _, name := range append([]string{"mirror-records", "runs", "settings.toml", helper.RunEnvFile, helper.SettingsLockFile, helper.StartLockFile, helper.ReservationsFolder, readings.OverrideFile}, helper.AvailabilityFiles...) {
		targets = append(targets, remote.Quote(path.Join(state, name)))
	}
	return "chmod -R u+w " + mirrorsDir + " 2>/dev/null; rm -rf -- " + strings.Join(targets, " ") +
		" && { rmdir " + remote.Quote(state) + " 2>/dev/null || true; }"
}

func Forget(d dirs.Dirs, name string) error {
	if err := mustBeAdded(d, name); err != nil {
		return err
	}
	if _, err := pool.Remove(d.Config, name); err != nil {
		return err
	}
	defer remote.Machine{Name: name, Sockets: d.Sockets}.Disconnect()
	return errors.Join(
		mirrors.ForgetMachine(d.State, name),
		checkoutsync.ForgetMachine(d.State, name),
		rejoin.ForgetMachine(d.State, name),
		lost.ForgetMachine(d.State, name),
		stalls.ForgetMachine(d.State, name),
		silence.ForgetMachine(d.State, name),
		permission.Open(d.State).WithdrawMachine(name),
	)
}

func Settings(d dirs.Dirs, name string, changes ...helper.SettingChange) (helper.Settings, error) {
	m, err := inPool(d, name)
	if err != nil {
		return helper.Settings{}, err
	}
	settings, err := machineSettings(m, d, changes)
	return settings, explainOffline(name, err)
}

func explainOffline(name string, err error) error {
	var unreachable *remote.UnreachableError
	if errors.As(err, &unreachable) {
		return fmt.Errorf("the Machine %s is offline, and its settings live on it, so ibx can't read or change them until it is back: %w", name, err)
	}
	return err
}

func machineSettings(m remote.Machine, d dirs.Dirs, changes []helper.SettingChange) (helper.Settings, error) {
	path, err := helper.Install(m, d.Helpers)
	if err != nil {
		return helper.Settings{}, err
	}
	return helper.Helper{Machine: m, Path: path, State: d.Machine}.Settings(changes...)
}

func inPool(d dirs.Dirs, name string) (remote.Machine, error) {
	machines, err := Pool(d)
	if err != nil {
		return remote.Machine{}, err
	}
	i := slices.IndexFunc(machines, func(m remote.Machine) bool { return m.Name == name })
	if i < 0 {
		return remote.Machine{}, fmt.Errorf("%s is not in the Pool; `ibx machine list` names the Machines", name)
	}
	return machines[i], nil
}

func mustBeAdded(d dirs.Dirs, name string) error {
	if name == remote.Sender().Name {
		return fmt.Errorf("%s is the Sender, which is always in the Pool; `ibx machine pause %[1]s` keeps Runs off it", name)
	}
	in, err := pool.Contains(d.Config, name)
	if err != nil {
		return err
	}
	if !in {
		return fmt.Errorf("%s is not in the Pool; `ibx machine list` names the Machines", name)
	}
	return nil
}

func size(bytes uint64) string {
	const mib, gib = 1 << 20, 1 << 30
	if bytes >= gib {
		return fmt.Sprintf("%.1f GiB", float64(bytes)/gib)
	}
	return fmt.Sprintf("%.1f MiB", float64(bytes)/mib)
}
