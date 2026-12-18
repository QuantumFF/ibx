package main_test

import (
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

func (o *oneMachine) ibxDo(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return run(t, o.sender.Command(o.ibx, args...))
}

func TestAPausedMachineTakesNoNewRunsUntilResumed(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	other := harness.NewSender(t, o.machine)
	other.AddMachine(t, o.ibx, o.machine)
	otherCheckout := other.NewCheckout(t, map[string]string{"b.txt": "b\n"})
	otherRun := func(t *testing.T) (int, string, string) {
		cmd := other.Command(o.ibx, "run", "cat b.txt")
		cmd.Dir = otherCheckout
		return run(t, cmd)
	}

	if exit, stdout, stderr := o.ibxDo(t, "machine", "pause", o.machine.Name); exit != 0 {
		t.Fatalf("ibx machine pause exited %d: %s%s", exit, stdout, stderr)
	}
	exit, stdout, stderr := run(t, other.Command(o.ibx, "machine", "settings", o.machine.Name))
	if exit != 0 || !strings.Contains(stdout, "paused true") {
		t.Errorf("the other Sender's ibx machine settings exited %d with %q, want paused true; stderr %q", exit, stdout, stderr)
	}
	exit, stdout, stderr = otherRun(t)
	if exit != ibxFailure || !hasIBXPrefix(stderr) || !strings.Contains(stderr, "Paused") || stdout != "" {
		t.Errorf("a Run on the Paused Machine exited %d with stdout %q and stderr %q, want %d and a message that it is Paused", exit, stdout, stderr, ibxFailure)
	}

	if exit, stdout, stderr := run(t, other.Command(o.ibx, "machine", "resume", o.machine.Name)); exit != 0 {
		t.Fatalf("ibx machine resume exited %d: %s%s", exit, stdout, stderr)
	}
	if exit, stdout, stderr := o.ibxDo(t, "machine", "settings", o.machine.Name); exit != 0 || !strings.Contains(stdout, "paused false") {
		t.Errorf("ibx machine settings exited %d with %q, want paused false; stderr %q", exit, stdout, stderr)
	}
	if exit, stdout, stderr := otherRun(t); exit != 0 || stdout != "b\n" {
		t.Errorf("a Run on the resumed Machine exited %d with stdout %q and stderr %q, want 0 and b", exit, stdout, stderr)
	}
}

func TestAMachineTakesNoRunsBeyondItsRunLimit(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	if exit, stdout, stderr := o.ibxDo(t, "machine", "set", o.machine.Name, "run_limit", "1"); exit != 0 {
		t.Fatalf("ibx machine set exited %d: %s%s", exit, stdout, stderr)
	}
	if exit, stdout, _ := o.ibxDo(t, "machine", "settings", o.machine.Name); exit != 0 || !strings.Contains(stdout, "run_limit 1") {
		t.Errorf("ibx machine settings printed %q, want run_limit 1", stdout)
	}

	done := make(chan int)
	go func() {
		exit, _, _ := o.ibxRun(t, "sleep 6")
		done <- exit
	}()
	o.waitFor(t, "the first Run to start", 30*time.Second, func() bool { return o.processes(t, "sleep 6") != "" })

	exit, stdout, stderr := o.ibxRun(t, "echo second")
	if exit != 0 || stdout != "second\n" || !strings.Contains(stderr, "limit of 1 Run") {
		t.Errorf("a second Run exited %d with stdout %q and stderr %q, want it to wait for the limit of 1 Run and print second", exit, stdout, stderr)
	}
	select {
	case exit := <-done:
		if exit != 0 {
			t.Errorf("the first Run exited %d, want 0", exit)
		}
	default:
		t.Error("the second Run ended before the first, though the Machine's limit is 1 Run")
	}
	if exit, stdout, stderr := o.ibxRun(t, "echo third"); exit != 0 || stdout != "third\n" {
		t.Errorf("a Run after the first ended exited %d with stdout %q and stderr %q, want 0 and third", exit, stdout, stderr)
	}
}

func TestAMachineSettingMustBeOneItKnows(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	for _, args := range [][]string{
		{"run_limit", "-1"},
		{"run_limit", "many"},
		{"colour", "blue"},
	} {
		exit, _, stderr := o.ibxDo(t, append([]string{"machine", "set", o.machine.Name}, args...)...)
		if exit != ibxFailure || !hasIBXPrefix(stderr) || !strings.Contains(stderr, args[0]) {
			t.Errorf("ibx machine set %s exited %d with %q, want %d and a message naming the setting", args, exit, stderr, ibxFailure)
		}
	}
	if exit, stdout, _ := o.ibxDo(t, "machine", "settings", o.machine.Name); exit != 0 || !strings.Contains(stdout, "run_limit none") {
		t.Errorf("ibx machine settings printed %q after refused changes, want run_limit none", stdout)
	}
}

func TestChangingAnOfflineMachinesSettingsSaysItIsOffline(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t, func(s *harness.Sender) { s.NoticeCutsWithin(t, 3*time.Second) })
	o.machine.Cut(t)
	defer o.machine.Restore(t)

	exit, _, stderr := o.ibxDo(t, "machine", "pause", o.machine.Name)
	if exit != ibxFailure || !hasIBXPrefix(stderr) || !strings.Contains(stderr, o.machine.Name+" is offline") {
		t.Errorf("pausing an offline Machine exited %d with %q, want %d and a message that it is offline", exit, stderr, ibxFailure)
	}
}
