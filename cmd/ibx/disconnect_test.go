package main_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

type oneMachine struct {
	ibx      string
	machine  *harness.Machine
	sender   *harness.Sender
	checkout string
}

func newOneMachine(t *testing.T, prepare ...func(*harness.Sender)) *oneMachine {
	t.Helper()
	ibx := harness.BuildIBX(t, "")
	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)
	for _, p := range prepare {
		p(sender)
	}
	sender.AddMachine(t, ibx, m)
	return &oneMachine{ibx: ibx, machine: m, sender: sender, checkout: sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})}
}

func (o *oneMachine) ibxRun(t *testing.T, command string) (int, string, string) {
	t.Helper()
	cmd := o.sender.Command(o.ibx, "run", command)
	cmd.Dir = o.checkout
	return run(t, cmd)
}

func (o *oneMachine) setUnattendedLimit(t *testing.T, limit string) {
	t.Helper()
	o.machine.Exec(t, fmt.Sprintf("mkdir -p ~/.local/state/ibx-dev && printf 'unattended_limit = \"%s\"\\n' > ~/.local/state/ibx-dev/settings.toml", limit))
}

func (o *oneMachine) processes(t *testing.T, pattern string) string {
	t.Helper()
	return o.machine.Exec(t, "pgrep -f -a "+shellQuote(pattern)+" | grep -v pgrep || true")
}

func (o *oneMachine) waitFor(t *testing.T, what string, within time.Duration, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("waited %s for %s", within, what)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func TestRunContinuesThroughABriefNetworkCut(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)

	done := make(chan struct{})
	var exit int
	var stdout, stderr string
	go func() {
		defer close(done)
		exit, stdout, stderr = o.ibxRun(t, "for i in $(seq 1 20); do echo $i; echo err$i >&2; sleep 1; done; exit 7")
	}()
	o.waitFor(t, "the Run to start", 30*time.Second, func() bool { return o.processes(t, "seq 1 20") != "" })
	time.Sleep(2 * time.Second)
	o.machine.Cut(t)
	time.Sleep(2 * time.Second)
	o.machine.DropConnections(t)
	time.Sleep(3 * time.Second)
	o.machine.Restore(t)
	<-done

	var wantOut, wantErr strings.Builder
	for i := 1; i <= 20; i++ {
		fmt.Fprintf(&wantOut, "%d\n", i)
		fmt.Fprintf(&wantErr, "err%d\n", i)
	}
	if exit != 7 || stdout != wantOut.String() || stderr != wantErr.String() {
		t.Errorf("exited %d with stdout %q and stderr %q, want 7, 1 to 20 and err1 to err20", exit, stdout, stderr)
	}
}

func TestRunNobodyWaitsForStopsAfterTheUnattendedLimit(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	o.setUnattendedLimit(t, "4s")

	cmd := o.sender.Command(o.ibx, "run", "sleep 1001 & sleep 1002")
	cmd.Dir = o.checkout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	o.waitFor(t, "the Run to start", 30*time.Second, func() bool { return o.processes(t, "sleep 100") != "" })
	time.Sleep(6 * time.Second)
	if o.processes(t, "sleep 1002") == "" {
		t.Fatal("the Run stopped while the Sender was still waiting for it")
	}
	_ = cmd.Process.Signal(os.Interrupt)
	_ = cmd.Wait()
	time.Sleep(time.Second)
	if o.processes(t, "sleep 1002") == "" {
		t.Fatal("the Run stopped as soon as ibx was interrupted without a terminal, before the unattended limit")
	}
	o.waitFor(t, "the Run and its children to stop", 20*time.Second, func() bool { return o.processes(t, "sleep 100") == "" })
}

func TestStopEndsARunAndEverythingItStarted(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)

	done := make(chan struct{})
	var exit int
	var stderr string
	go func() {
		defer close(done)
		exit, _, stderr = o.ibxRun(t, "setsid sleep 1003 & (sleep 1004 &) ; sleep 1005")
	}()
	o.waitFor(t, "the Run to start", 30*time.Second, func() bool { return o.processes(t, "sleep 1005") != "" })

	runsExit, runs, runsErr := run(t, o.sender.Command(o.ibx, "runs"))
	fields := strings.Split(strings.TrimSpace(runs), "\t")
	if runsExit != 0 || len(fields) != 4 || fields[0] != o.machine.Name || fields[2] != "running" {
		t.Fatalf("ibx runs exited %d and printed %q, want one running Run on %s\nstderr %q", runsExit, runs, o.machine.Name, runsErr)
	}
	id := fields[1]

	if stopExit, _, stopErr := run(t, o.sender.Command(o.ibx, "stop", id)); stopExit != 0 {
		t.Fatalf("ibx stop %s exited %d\nstderr %q", id, stopExit, stopErr)
	}
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("ibx run still waits after ibx stop")
	}
	if exit != 143 || !hasIBXPrefix(stderr) || !strings.Contains(stderr, id) {
		t.Errorf("ibx run exited %d with stderr %q, want 143 and an ibx message naming the Run", exit, stderr)
	}
	if left := o.processes(t, "sleep 100"); left != "" {
		t.Errorf("the Run left processes behind:\n%s", left)
	}
	if stopExit, _, stopErr := run(t, o.sender.Command(o.ibx, "stop", "0123456789abcdef")); stopExit != ibxFailure || !hasIBXPrefix(stopErr) {
		t.Errorf("ibx stop of an unknown Run exited %d with %q, want %d and an ibx message", stopExit, stopErr, ibxFailure)
	}
}

func TestCtrlCInATerminalStopsTheRunAtOnce(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)

	cmd := o.sender.Command(o.ibx, "run", "sleep 1001 & sleep 1002")
	cmd.Dir = o.checkout
	term := harness.StartInTerminal(t, cmd)
	o.waitFor(t, "the Run to start", 30*time.Second, func() bool { return o.processes(t, "sleep 1002") != "" })

	pressed := time.Now()
	term.PressCtrlC(t)
	exited := make(chan struct{})
	var exit int
	var output string
	var err error
	go func() {
		defer close(exited)
		exit, output, err = term.Wait()
	}()
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		t.Fatal("ibx run still waits 10 seconds after Ctrl-C")
	}
	if err != nil || exit != 130 {
		t.Errorf("ibx run exited %d (%v) after Ctrl-C, want 130\noutput %q", exit, err, output)
	}
	if took := time.Since(pressed); took > 3*time.Second {
		t.Errorf("ibx run took %s to stop after Ctrl-C", took)
	}
	if left := o.processes(t, "sleep 100"); left != "" {
		t.Errorf("the Run left processes behind:\n%s", left)
	}
}
