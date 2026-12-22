package main_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

func senderState(sender *harness.Sender) string {
	return filepath.Join(sender.Home, ".local", "state", "ibx-dev")
}

func passTimeOnSender(t *testing.T, sender *harness.Sender, d time.Duration) {
	t.Helper()
	content := fmt.Sprintf(`{"now": %q}`, time.Now().Add(d).Format(time.RFC3339Nano))
	if err := os.WriteFile(filepath.Join(senderState(sender), "test-readings.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (p *lostPool) status(t *testing.T, m *harness.Machine) string {
	t.Helper()
	exit, stdout, stderr := run(t, p.sender.Command(p.ibx, "status"))
	if exit != 0 {
		t.Fatalf("ibx status exited %d: %s", exit, stderr)
	}
	for line := range strings.Lines(stdout) {
		if strings.HasPrefix(line, m.Name+"\t") {
			return line
		}
	}
	t.Fatalf("ibx status has no line for %s:\n%s", m.Name, stdout)
	return ""
}

func TestAfterAStalledCopyLaterRunsSkipTheMachineUntilThePeriodEnds(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 2, map[string]string{"a.txt": "a\n"})
	stalling, other := p.machines[0], p.machines[1]
	setLoad(t, stalling, 0)
	setLoad(t, other, 6)
	p.sender.SilenceCopiesTo(t, stalling)

	if e := <-p.startRun(t, "cat a.txt"); e.exit != 0 || !strings.Contains(e.stderr, "copy to "+stalling.Name+" failed") {
		t.Fatalf("ibx run exited %d with stderr %q, want the Run to leave %s after its copy failed", e.exit, e.stderr, stalling.Name)
	}
	p.sender.RestoreCopies(t)

	if e := <-p.startRun(t, "cat a.txt"); e.exit != 0 || e.stdout != "a\n" || e.stderr != "" {
		t.Errorf("the next ibx run exited %d with stdout %q and stderr %q, want the file and nothing else", e.exit, e.stdout, e.stderr)
	}
	entries := readLog(t, p.sender, p.ibx)
	if len(entries) != 3 || entries[0].Machine != stalling.Name || entries[1].Machine != other.Name {
		t.Fatalf("the log has %+v, want the stalled copy, its Run on %s and one more Run", entries, other.Name)
	}
	if next := entries[2]; next.Machine != other.Name || !strings.Contains(next.Reason, stalling.Name+" is unreachable: a copy to it stalled") {
		t.Errorf("the next Run went to %s with the reason %q, want %s and why %s was skipped", next.Machine, next.Reason, other.Name, stalling.Name)
	}
	if got := p.status(t, stalling); !strings.Contains(got, "a copy to it stalled") {
		t.Errorf("ibx status says %q, want why ibx leaves it out", got)
	}

	p.sender.InstallProgram(t, "ssh", "#!/bin/sh\necho 'no route to host' >&2\nexit 255\n")
	if got := p.status(t, stalling); !strings.Contains(got, "can't reach the Machine") || !strings.Contains(got, "a copy to it stalled") {
		t.Errorf("without a connection ibx status says %q, want that and the stalled copy", got)
	}
	p.sender.RestoreCopies(t)

	passTimeOnSender(t, p.sender, 6*time.Minute)

	if got := p.status(t, stalling); !strings.Contains(got, "can take Runs") {
		t.Errorf("once the period is over ibx status says %q, want that it can take Runs", got)
	}
	runIn(t, p.ibx, p.sender, p.checkout, "true")
	entries = readLog(t, p.sender, p.ibx)
	if last := entries[len(entries)-1]; last.Machine != stalling.Name {
		t.Errorf("once the period is over the next Run went to %s with the reason %q, want %s", last.Machine, last.Reason, stalling.Name)
	}
}

func TestTheSenderInUseTakesRunsWhileTheOnlyOtherMachineIsLeftOut(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 1, map[string]string{"a.txt": "a\n"})
	stalling := p.machines[0]
	setLoad(t, stalling, 0)
	lendSender(t, p.ibx, p.sender)
	p.sender.SilenceCopiesTo(t, stalling)
	p.sender.BreakCopies(t, stalling, 1)

	for _, attempt := range []string{"the Run whose second copy stalled", "the next Run"} {
		e := <-p.startRun(t, "cat a.txt")
		if e.exit != 0 || e.stdout != "a\n" || strings.Count(e.stderr, "\n") != 1 || !strings.Contains(e.stderr, "leaves out "+stalling.Name+" until ") {
			t.Fatalf("%s exited %d with stdout %q and stderr %q, want the file and one line that says until when %s is left out", attempt, e.exit, e.stdout, e.stderr, stalling.Name)
		}
		p.sender.RestoreCopies(t)
	}
	if entries := readLog(t, p.sender, p.ibx); len(entries) != 3 || !strings.Contains(entries[0].Error, "second copy") {
		t.Errorf("the log has %+v, want one failed attempt on %s and two Runs on the Sender", entries, stalling.Name)
	}

	if exit, stdout, stderr := run(t, p.sender.Command(p.ibx, "machine", "remove", "--forget", stalling.Name)); exit != 0 {
		t.Fatalf("ibx machine remove exited %d: %s%s", exit, stdout, stderr)
	}
	p.sender.AddMachine(t, p.ibx, stalling)
	runIn(t, p.ibx, p.sender, p.checkout, "true")
	entries := readLog(t, p.sender, p.ibx)
	if last := entries[len(entries)-1]; last.Machine != stalling.Name {
		t.Errorf("after %s was removed and added again the Run went to %s with the reason %q", stalling.Name, last.Machine, last.Reason)
	}
}

func TestAWaitForAnotherSyncDoesNotMakeAQuickFailureAStall(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 1, map[string]string{"a.txt": "a\n"})
	flaky := p.machines[0]
	setLoad(t, flaky, 0)
	runIn(t, p.ibx, p.sender, p.checkout, "true")
	lendSender(t, p.ibx, p.sender)
	locks, err := filepath.Glob(filepath.Join(senderState(p.sender), "sync", "*.lock"))
	if err != nil || len(locks) != 1 {
		t.Fatalf("found the sync locks %v, %v; want one", locks, err)
	}
	other, err := os.OpenFile(locks[0], os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()
	p.sender.BreakCopies(t, flaky, manyTimes)
	if err := os.WriteFile(filepath.Join(p.checkout, "a.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(other.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}

	done := p.startRun(t, "true")
	select {
	case e := <-done:
		t.Fatalf("ibx run exited %d with stderr %q while another sync held the Mirror", e.exit, e.stderr)
	case <-time.After(8 * time.Second):
	}
	if err := syscall.Flock(int(other.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}

	if e := <-done; e.exit != 0 || !strings.Contains(e.stderr, "the next command tries the other Machines again") {
		t.Errorf("ibx run exited %d with stderr %q, want the Sender to take it and no Machine left out", e.exit, e.stderr)
	}
	entries := readLog(t, p.sender, p.ibx)
	if failed := entries[len(entries)-2]; failed.Machine != flaky.Name || !strings.Contains(failed.Error, "second copy failed") {
		t.Errorf("the attempt before it is %+v, want two quick failures on %s", failed, flaky.Name)
	}
}

func TestAQueuedRunDoesNotTakeThePlaceOfAStalledCopy(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 1, map[string]string{"a.txt": "a\n"})
	stalling := p.machines[0]
	setLoad(t, stalling, 0)
	lendSender(t, p.ibx, p.sender)
	if exit, stdout, stderr := run(t, p.sender.Command(p.ibx, "machine", "set", stalling.Name, "run_limit", "1")); exit != 0 {
		t.Fatalf("ibx machine set exited %d: %s%s", exit, stdout, stderr)
	}
	p.sender.SilenceCopiesTo(t, stalling)

	first := startRun(t, p.ibx, p.sender, p.checkout, "echo first")
	waitForProcess(t, stalling, "helper [h]old")
	queued := startRun(t, p.ibx, p.sender, p.sender.NewCheckout(t, map[string]string{"a.txt": "a\n"}), "echo queued")
	waitUntil(t, "the second Run to join the Queue", 8*time.Second, func() bool {
		return strings.Contains(queued.stderr.String(), "in the Queue of "+stalling.Name)
	})

	if exit := first.wait(t, 40*time.Second); exit != 0 {
		t.Errorf("the first Run exited %d with stderr %q", exit, first.stderr.String())
	}
	if exit := queued.wait(t, 40*time.Second); exit != 0 {
		t.Errorf("the queued Run exited %d with stderr %q", exit, queued.stderr.String())
	}
	tried := 0
	for _, e := range readLog(t, p.sender, p.ibx) {
		if e.Machine == stalling.Name {
			tried++
		}
	}
	if tried != 1 {
		t.Errorf("%d Runs copied to %s, want only the first", tried, stalling.Name)
	}
}
