package main_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

func machineEnv(t *testing.T, sender *harness.Sender, ibx, dir, name string) (int, string, string) {
	t.Helper()
	stdinReader, stdinWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = errors.Join(stdinReader.Close(), stdinWriter.Close()) }()
	cmd := sender.Command(ibx, "machine", "env", name)
	cmd.Dir = dir
	cmd.Stdin = stdinReader
	stop := time.AfterFunc(30*time.Second, func() {
		t.Error("ibx machine env waited for its standard input to end")
		_ = stdinWriter.Close()
	})
	defer stop.Stop()
	return run(t, cmd)
}

func setMachineEnv(t *testing.T, sender *harness.Sender, ibx, dir, name, text string) (int, string, string) {
	t.Helper()
	cmd := sender.Command(ibx, "machine", "env", "set", name)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(text)
	return run(t, cmd)
}

func installGreet(t *testing.T, m *harness.Machine) {
	t.Helper()
	m.Exec(t, `mkdir -p ~/envtools && printf '#!/bin/sh\necho "hello from $GREETING"\n' > ~/envtools/greet && chmod +x ~/envtools/greet`)
}

const greetEnv = `PATH="$HOME/envtools:$PATH"
if [ "$(id -u)" -ge 0 ]; then
  export GREETING=the-run-environment
fi
`

func TestRunsAndSetupScriptsGetTheMachinesRunEnvironment(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"a.txt": "a\n"})
	m := p.machines[0]
	installGreet(t, m)

	if exit, stdout, stderr := setMachineEnv(t, p.sender, p.ibx, p.checkout, m.Name, greetEnv); exit != 0 {
		t.Fatalf("saving the Run Environment exited %d\nstdout %q\nstderr %q", exit, stdout, stderr)
	}
	if exit, stdout, stderr := machineEnv(t, p.sender, p.ibx, p.checkout, m.Name); exit != 0 || stdout != greetEnv {
		t.Errorf("ibx machine env exited %d and printed %q (stderr %q), want 0 and the saved Run Environment", exit, stdout, stderr)
	}

	if exit, _, stderr := setMachineEnv(t, p.sender, p.ibx, p.checkout, m.Name, ""); exit != ibxFailure || !strings.Contains(stderr, "saved nothing") {
		t.Errorf("saving a Run Environment from an empty standard input exited %d with %q, want %d and no change", exit, stderr, ibxFailure)
	}

	p.save(t, p.checkout, "[setup]\nscript = \"greet > ~/setup-saw\"\n")
	if got := p.mustRun(t, p.checkout, "greet"); got != "hello from the-run-environment\n" {
		t.Errorf("a Run printed %q, want the greeting from the Run Environment", got)
	}
	if got := m.Exec(t, "cat ~/setup-saw"); got != "hello from the-run-environment\n" {
		t.Errorf("the Setup Script wrote %q, want the greeting from the Run Environment", got)
	}
}

func TestARunEnvironmentThatFailsKeepsTheCommandFromRunning(t *testing.T) {
	t.Parallel()
	o := newOneMachine(t)
	name := o.machine.Name

	exit, _, stderr := setMachineEnv(t, o.sender, o.ibx, o.checkout, name, "export A=1\nfalse\n")
	if exit != ibxFailure || !hasIBXPrefix(stderr) || !strings.Contains(stderr, "exit status 1") {
		t.Errorf("saving a Run Environment that fails exited %d with %q, want %d and the failure", exit, stderr, ibxFailure)
	}
	if exit, stdout, stderr := machineEnv(t, o.sender, o.ibx, o.checkout, name); exit != 0 || stdout != "" || !strings.Contains(stderr, "no Run Environment") {
		t.Errorf("ibx machine env after a refused save exited %d with stdout %q and stderr %q, want no Run Environment", exit, stdout, stderr)
	}

	o.machine.Exec(t, "mkdir -p "+machineState+" && printf 'if then\\n' > "+machineState+"/run-env.sh")
	exit, stdout, stderr := o.ibxRun(t, "echo ran")
	if exit != ibxFailure || stdout != "" {
		t.Errorf("a Run with a broken Run Environment exited %d with stdout %q, want %d and nothing", exit, stdout, ibxFailure)
	}
	for _, want := range []string{"ibx: the Run Environment", "run-env.sh", "ibx machine env " + name} {
		if !strings.Contains(stderr, want) {
			t.Errorf("the Run's stderr doesn't say %q:\n%s", want, stderr)
		}
	}

	if exit, stdout, stderr := setMachineEnv(t, o.sender, o.ibx, o.checkout, name, "\n"); exit != 0 {
		t.Fatalf("emptying the Run Environment exited %d\nstdout %q\nstderr %q", exit, stdout, stderr)
	}
	if exit, stdout, stderr := o.ibxRun(t, "echo ran"); exit != 0 || stdout != "ran\n" {
		t.Errorf("a Run after emptying the Run Environment exited %d with stdout %q and stderr %q, want 0 and ran", exit, stdout, stderr)
	}
	if machineHas(t, o.machine, machineState+"/run-env.sh") {
		t.Error("the Run Environment file is still on the Machine after emptying it")
	}
}

const heavySettings = `[commands."greet loudly"]
heavy = true

[commands."bash -c true"]
heavy = true

[commands."absent-light-tool"]
short = true
`

func TestAddingAMachineWarnsWhenAProgramOfAHeavyCommandIsMissingFromItsRuns(t *testing.T) {
	t.Parallel()
	ibx := harness.BuildIBX(t, "")
	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)
	checkout := sender.NewCheckout(t, map[string]string{"ibx.toml": heavySettings})
	other := sender.NewCheckout(t, map[string]string{"ibx.toml": "[commands.\"other-tool build\"]\nheavy = true\n"})
	status := sender.Command(ibx, "project", "status")
	status.Dir = other
	if exit, _, stderr := run(t, status); exit != 0 {
		t.Fatalf("ibx project status exited %d\n%s", exit, stderr)
	}

	add := sender.Command(ibx, "machine", "add", m.Name)
	add.Dir = checkout
	term := harness.StartInTerminal(t, add)
	term.WaitFor(t, "[y/N]")
	term.Type(t, "y\n")
	exit, output, err := term.Wait()
	if err != nil || exit != 0 {
		t.Fatalf("ibx machine add exited %d: %v\n%s", exit, err, output)
	}
	warning := missingWarning(output)
	for _, want := range []string{m.Name, "greet", "other-tool", "ibx machine env " + m.Name} {
		if !strings.Contains(warning, want) {
			t.Errorf("the warning doesn't say %q:\n%s", want, output)
		}
	}
	for _, found := range []string{"bash", "absent-light-tool"} {
		if strings.Contains(warning, found) {
			t.Errorf("the warning names %s, which it shouldn't:\n%s", found, output)
		}
	}
	if !strings.Contains(output, "Added "+m.Name) {
		t.Errorf("the Machine wasn't added:\n%s", output)
	}

	installGreet(t, m)
	_, _, stderr := setMachineEnv(t, sender, ibx, checkout, m.Name, greetEnv)
	if warning := missingWarning(stderr); strings.Contains(warning, "greet") || !strings.Contains(warning, "other-tool") {
		t.Errorf("saving a Run Environment that finds greet warned %q, want only other-tool", stderr)
	}
}

func missingWarning(output string) string {
	for line := range strings.Lines(output) {
		if strings.Contains(line, "ibx: ") && strings.Contains(line, "can't find") {
			return line
		}
	}
	return ""
}
