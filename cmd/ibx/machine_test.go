package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

func machineList(t *testing.T, ibx string, sender *harness.Sender) string {
	t.Helper()
	out, err := sender.Command(ibx, "machine", "list").Output()
	if err != nil {
		t.Fatalf("ibx machine list: %v", err)
	}
	added, found := strings.CutSuffix(string(out), sender.Name+"\n")
	if !found {
		t.Errorf("ibx machine list printed %q, which doesn't end with the Sender %s", out, sender.Name)
	}
	return added
}

func machineHas(t *testing.T, m *harness.Machine, path string) bool {
	t.Helper()
	return strings.TrimSpace(m.Exec(t, "test -e "+path+" && echo yes || echo no")) == "yes"
}

func addInTerminal(t *testing.T, ibx string, sender *harness.Sender, name string) *harness.Terminal {
	t.Helper()
	return harness.StartInTerminal(t, sender.Command(ibx, "machine", "add", name))
}

func TestAddingAMachineChecksItAndAsksBeforeInstalling(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildTestIBX(t)
	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)
	setReadings(t, m, map[string]any{
		"disk":   map[string]any{"total": 100 << 30, "free": 42 << 30},
		"memory": map[string]any{"total": 16 << 30, "available": 7 << 30},
	})

	term := addInTerminal(t, ibx, sender, m.Name)
	term.WaitFor(t, "[y/N]")
	if machineHas(t, m, machineState+"/helpers") {
		t.Error("the helper folder exists on the Machine before the person agreed")
	}
	term.Type(t, "y\n")
	exit, output, err := term.Wait()
	if err != nil || exit != 0 {
		t.Fatalf("exited %d: %v\n%s", exit, err, output)
	}

	for _, want := range []string{"Connected to " + m.Name, "Linux", "rsync", "bash", "42.0 GiB free of 100.0 GiB", "7.0 GiB available of 16.0 GiB", "the helper", machineState[2:] + "/helpers", "ibx dev"} {
		if !strings.Contains(output, want) {
			t.Errorf("the output doesn't say %q:\n%s", want, output)
		}
	}
	if got := machineList(t, ibx, sender); got != m.Name+"\n" {
		t.Errorf("ibx machine list printed %q, want %q", got, m.Name+"\n")
	}
	if !machineHas(t, m, machineState+"/helpers/ibx-*") {
		t.Error("no helper on the Machine after the person agreed")
	}

	again := sender.Command(ibx, "machine", "add", m.Name)
	if exit, _, stderr := run(t, again); exit != 0 || !strings.Contains(stderr, "already in the Pool") {
		t.Errorf("adding it again exited %d with %q, want 0 and a message that it is already in the Pool", exit, stderr)
	}
}

func TestAMachineIsNotAddedUntilThePersonAgrees(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)

	t.Run("without a terminal", func(t *testing.T) {
		exit, stdout, stderr := run(t, sender.Command(ibx, "machine", "add", m.Name))
		if exit != ibxFailure || !hasIBXPrefix(stderr) || !strings.Contains(stderr, "terminal") || !strings.Contains(stdout, "rsync") {
			t.Errorf("exited %d with stdout %q and stderr %q, want the checks, %d and a message about the terminal", exit, stdout, stderr, ibxFailure)
		}
	})

	t.Run("when the person says no", func(t *testing.T) {
		term := addInTerminal(t, ibx, sender, m.Name)
		term.WaitFor(t, "[y/N]")
		term.Type(t, "n\n")
		exit, output, err := term.Wait()
		if err != nil || exit != 0 || !strings.Contains(output, "Nothing installed") {
			t.Errorf("exited %d: %v\n%s\nwant 0 and that nothing was installed", exit, err, output)
		}
	})

	if got := machineList(t, ibx, sender); got != "" {
		t.Errorf("ibx machine list printed %q, want nothing", got)
	}
	if machineHas(t, m, machineState) {
		t.Errorf("the Machine has %s, want nothing installed", machineState)
	}
}

func TestAnUnreachableMachineIsNotAdded(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)

	term := addInTerminal(t, ibx, sender, "unreachable.invalid")
	exit, output, err := term.Wait()
	if err != nil || exit != ibxFailure || !strings.Contains(output, "ibx: ") || !strings.Contains(output, "can't reach") {
		t.Errorf("exited %d: %v\n%s\nwant %d and a message that ibx can't reach it", exit, err, output, ibxFailure)
	}
	if got := machineList(t, ibx, sender); got != "" {
		t.Errorf("ibx machine list printed %q, want nothing", got)
	}
}

func TestMachineNameMustBeAnSSHName(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)

	for _, name := range []string{"-oProxyCommand=true", "", "two words"} {
		exit, _, stderr := run(t, sender.Command(ibx, "machine", "add", name))
		if exit != ibxFailure || !hasIBXPrefix(stderr) {
			t.Errorf("ibx machine add %q exited %d with %q, want %d and an ibx message", name, exit, stderr, ibxFailure)
		}
	}
}

func TestRemovingAMachineLeavesNothingBehind(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{".gitignore": ".env\n", "code.txt": "code\n"})
	write(t, s.checkout, ".env", "TOKEN="+secretValue+"\n")
	if exit, output := s.allowInTerminal(t, s.checkout, "y"); exit != 0 {
		t.Fatalf("ibx permission allow exited %d\n%s", exit, output)
	}
	s.mustRun(t, "true")
	if exit, _, stderr := setMachineEnv(t, s.sender, s.ibx, s.checkout, s.machine.Name, "export A=1\n"); exit != 0 {
		t.Fatalf("saving a Run Environment exited %d\n%s", exit, stderr)
	}
	if !hasMirror(t, s.machine, s.checkout) {
		t.Fatal("no Mirror on the Machine after a Run")
	}
	sent := filepath.Join(s.sender.Home, ".local", "state", "ibx-dev", "sent-mirrors", s.machine.Name+".json")
	if _, err := os.Stat(sent); err != nil {
		t.Fatalf("the Sender has no list of the Mirrors it sent: %v", err)
	}

	exit, stdout, stderr := run(t, s.sender.Command(s.ibx, "machine", "remove", s.machine.Name))
	if exit != 0 {
		t.Fatalf("exited %d\nstdout %q\nstderr %q", exit, stdout, stderr)
	}

	if machineHas(t, s.machine, machineState) {
		t.Errorf("%s is still on the Machine:\n%s", machineState, s.machine.Exec(t, "find "+machineState))
	}
	if got := machineList(t, s.ibx, s.sender); got != "" {
		t.Errorf("ibx machine list printed %q, want nothing", got)
	}
	if _, err := os.Stat(sent); !os.IsNotExist(err) {
		t.Errorf("the Sender still lists the Mirrors it sent there: %v", err)
	}
	if _, list, _ := s.permission(t, s.checkout, "list"); strings.Contains(list, s.machine.Name) {
		t.Errorf("ibx permission list still names the Machine:\n%s", list)
	}

	exit, _, stderr = run(t, s.sender.Command(s.ibx, "machine", "remove", s.machine.Name))
	if exit != ibxFailure || !strings.Contains(stderr, "not in the Pool") {
		t.Errorf("removing it again exited %d with %q, want %d and that it is not in the Pool", exit, stderr, ibxFailure)
	}
}

func TestAnUnreachableMachineIsRemovedOnlyFromTheSender(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)
	sender.NoticeCutsWithin(t, 3*time.Second)
	sender.AddMachine(t, ibx, m)
	m.Cut(t)

	exit, _, stderr := run(t, sender.Command(ibx, "machine", "remove", m.Name))
	if exit != ibxFailure || !strings.Contains(stderr, "can't reach") || !strings.Contains(stderr, "--forget") {
		t.Errorf("exited %d with %q, want %d, that ibx can't reach it and the --forget option", exit, stderr, ibxFailure)
	}
	if got := machineList(t, ibx, sender); got != m.Name+"\n" {
		t.Errorf("ibx machine list printed %q, want the Machine still there", got)
	}

	exit, _, stderr = run(t, sender.Command(ibx, "machine", "remove", "--forget", m.Name))
	if exit != 0 || !strings.Contains(stderr, "stay") {
		t.Errorf("--forget exited %d with %q, want 0 and a message that its files stay there", exit, stderr)
	}
	if got := machineList(t, ibx, sender); got != "" {
		t.Errorf("ibx machine list printed %q, want nothing", got)
	}
}
