package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

const (
	manyTimes             = 1000
	rsyncStoppedOverThere = `#!/bin/sh
cat >&2 <<'END'
rsync error: received SIGINT, SIGTERM, or SIGHUP (code 20) at rsync.c(874) [generator=3.5.2]
rsync: connection unexpectedly closed (591 bytes received so far) [sender]
rsync error: received SIGINT, SIGTERM, or SIGHUP (code 20) at io.c(303) [sender=3.5.2]
END
exit 20
`
)

func lendSender(t *testing.T, ibx string, sender *harness.Sender) {
	t.Helper()
	for _, args := range [][]string{{"resume", sender.Name}, {"set", sender.Name, "only_when_idle", "true"}} {
		if exit, stdout, stderr := run(t, sender.Command(ibx, append([]string{"machine"}, args...)...)); exit != 0 {
			t.Fatalf("ibx machine %v exited %d: %s%s", args, exit, stdout, stderr)
		}
	}
}

func TestARunWhoseCopyKeepsFailingGoesToAnotherMachine(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 2, map[string]string{"a.txt": "a\n"})
	flaky, other := p.machines[0], p.machines[1]
	setLoad(t, flaky, 0)
	setLoad(t, other, 6)
	p.sender.BreakCopies(t, flaky, manyTimes)

	e := <-p.startRun(t, "cat a.txt")

	if e.exit != 0 || e.stdout != "a\n" {
		t.Fatalf("ibx run exited %d with stdout %q and stderr %q, want the result from %s", e.exit, e.stdout, e.stderr, other.Name)
	}
	if strings.Count(e.stderr, "\n") != 1 || !strings.Contains(e.stderr, "copy to "+flaky.Name+" failed") || !strings.Contains(e.stderr, other.Name) {
		t.Errorf("stderr %q, want one line that says the copy to %s failed and the Run went to %s", e.stderr, flaky.Name, other.Name)
	}
	entries := readLog(t, p.sender, p.ibx)
	if len(entries) != 2 || entries[0].Machine != flaky.Name || !strings.Contains(entries[0].Error, "copying") || entries[1].Machine != other.Name || entries[1].Error != "" {
		t.Errorf("the log has %+v, want the failed copy to %s and then the Run on %s", entries, flaky.Name, other.Name)
	}
}

func TestACopyThatFailsOnceIsTriedAgainOnTheSameMachine(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 2, map[string]string{"a.txt": "a\n"})
	flaky, other := p.machines[0], p.machines[1]
	setLoad(t, flaky, 0)
	setLoad(t, other, 6)
	p.sender.BreakCopies(t, flaky, 1)

	e := <-p.startRun(t, "cat a.txt")

	if e.exit != 0 || e.stdout != "a\n" || e.stderr != "" {
		t.Fatalf("ibx run exited %d with stdout %q and stderr %q, want the file and nothing else", e.exit, e.stdout, e.stderr)
	}
	entries := readLog(t, p.sender, p.ibx)
	if len(entries) != 1 || entries[0].Machine != flaky.Name || !strings.Contains(entries[0].Reason, "the first copy failed") {
		t.Errorf("the log has %+v, want one Run on %s with a reason that mentions the first copy", entries, flaky.Name)
	}
}

func TestTheSenderTakesTheRunWhileCopiesToTheOnlyOtherMachineFail(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 1, map[string]string{"a.txt": "a\n"})
	flaky := p.machines[0]
	setLoad(t, flaky, 0)
	lendSender(t, p.ibx, p.sender)
	p.sender.BreakCopies(t, flaky, manyTimes)

	e := <-p.startRun(t, "touch made-here; exit 3")

	if e.exit != 3 || strings.Count(e.stderr, "\n") != 1 || !strings.Contains(e.stderr, "no other Machine is reachable") {
		t.Errorf("ibx run exited %d with stderr %q, want 3 and one line that says why the command ran here", e.exit, e.stderr)
	}
	if _, err := os.Stat(filepath.Join(p.checkout, "made-here")); err != nil {
		t.Errorf("the Run left no file in the real Checkout: %v", err)
	}

	p.sender.BreakCopies(t, flaky, 0)
	setLoad(t, flaky, 0)
	runIn(t, p.ibx, p.sender, p.checkout, "true")
	entries := readLog(t, p.sender, p.ibx)
	if last := entries[len(entries)-1]; last.Machine != flaky.Name {
		t.Errorf("once copies work again the next Run went to %s with the reason %q, want %s", last.Machine, last.Reason, flaky.Name)
	}
}

func TestTheSenderInUseTakesTheRunWhileNoOtherMachineAnswers(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 1, map[string]string{"a.txt": "a\n"})
	lendSender(t, p.ibx, p.sender)
	p.sender.NoticeCutsWithin(t, 3*time.Second)
	p.machines[0].Cut(t)

	e := <-p.startRun(t, "cat a.txt")

	if e.exit != 0 || e.stdout != "a\n" || strings.Count(e.stderr, "\n") != 1 || !strings.Contains(e.stderr, "no other Machine is reachable") {
		t.Errorf("ibx run exited %d with stdout %q and stderr %q, want the file and one line that says why the command ran here", e.exit, e.stdout, e.stderr)
	}
}

func TestACopyThatFailsOnTheSendersSideEndsTheRun(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 1, map[string]string{"a.txt": "a\n"})
	setLoad(t, p.machines[0], 0)
	lendSender(t, p.ibx, p.sender)
	if err := os.WriteFile(filepath.Join(p.checkout, ".git", "unreadable"), nil, 0); err != nil {
		t.Fatal(err)
	}

	e := <-p.startRun(t, "touch made-here")

	if e.exit != ibxFailure || !strings.Contains(e.stderr, "Permission denied") || fileExists(filepath.Join(p.checkout, "made-here")) {
		t.Errorf("ibx run exited %d with stderr %q, want %d, the file it couldn't read, and no Run", e.exit, e.stderr, ibxFailure)
	}
}

func TestAFailedCopyEndsTheRunWhenAnotherAvailabilityRuleKeepsItOffTheSender(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 1, map[string]string{"a.txt": "a\n"})
	setLoad(t, p.machines[0], 0)
	lendSender(t, p.ibx, p.sender)
	self, err := os.ReadFile("/proc/self/comm")
	if err != nil {
		t.Fatal(err)
	}
	if exit, stdout, stderr := run(t, p.sender.Command(p.ibx, "machine", "set", p.sender.Name, "not_while_running", strings.TrimSpace(string(self)))); exit != 0 {
		t.Fatalf("ibx machine set exited %d: %s%s", exit, stdout, stderr)
	}
	p.sender.BreakCopies(t, p.machines[0], manyTimes)

	select {
	case e := <-p.startRun(t, "true"):
		if e.exit != ibxFailure || !strings.Contains(e.stderr, "the copy to it failed") || !strings.Contains(e.stderr, "not_while_running") {
			t.Errorf("ibx run exited %d with stderr %q, want %d and why neither Machine can take the Run", e.exit, e.stderr, ibxFailure)
		}
	case <-time.After(30 * time.Second):
		t.Error("ibx run still waited 30 seconds after its only copy failed")
	}
}

func TestAQueuedRunOutlastsAMomentOfLowMemoryAfterAFailedCopy(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 2, map[string]string{"a.txt": "a\n"})
	flaky, busy := p.machines[0], p.machines[1]
	oneCore := func(memory int) {
		setRuleReadings(t, busy, 0, map[string]any{
			"cpu":    map[string]any{"cores": 1, "busy": 0, "total": 1},
			"memory": map[string]any{"total": 16 << 30, "available": memory},
		})
	}
	oneCore(12 << 30)
	setLoad(t, flaky, 8)
	hold := startRun(t, p.ibx, p.sender, p.checkout, "touch ~/holding; while [ ! -e ~/go ]; do sleep 0.2; done")
	waitUntil(t, "the first Run to start", 30*time.Second, func() bool {
		return strings.TrimSpace(busy.Exec(t, "test -e ~/holding && echo yes || echo no")) == "yes"
	})
	setLoad(t, flaky, 0)
	p.sender.BreakCopies(t, flaky, manyTimes)

	r := startRun(t, p.ibx, p.sender, p.checkout, "cat a.txt")
	waitUntil(t, "the Run to join the Queue", 20*time.Second, func() bool {
		return strings.Contains(r.stderr.String(), "number 1 in the Queue of "+busy.Name)
	})
	oneCore(1 << 20)
	waitUntil(t, "a round without enough memory", 20*time.Second, func() bool {
		return !r.running() || strings.Contains(r.stderr.String(), "not in any Machine's Queue yet")
	})
	oneCore(12 << 30)
	busy.Exec(t, "touch ~/go")

	if exit := r.wait(t, 20*time.Second); exit != 0 || r.stdout.String() != "a\n" {
		t.Errorf("the queued Run exited %d with stdout %q and stderr %q, want the file from %s", exit, r.stdout.String(), r.stderr.String(), busy.Name)
	}
	hold.wait(t, 10*time.Second)
}

func TestStoppingTheCopyOnTheSenderEndsTheRun(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 1, map[string]string{"a.txt": "a\n"})
	setLoad(t, p.machines[0], 0)
	lendSender(t, p.ibx, p.sender)
	p.sender.SilenceCopies(t)

	done := p.startRun(t, "touch made-here")
	waitForProcess(t, p.machines[0], "helper [h]old")
	if out, err := exec.Command("pkill", "-INT", "-f", "^rsync .*"+p.checkout).CombinedOutput(); err != nil {
		t.Fatalf("found no copy to stop: %v %s", err, out)
	}

	e := <-done
	if e.exit != ibxFailure || !strings.Contains(e.stderr, "copying") || fileExists(filepath.Join(p.checkout, "made-here")) {
		t.Errorf("ibx run exited %d with stderr %q, want %d, the stopped copy, and no Run", e.exit, e.stderr, ibxFailure)
	}
}

func TestACopyStoppedOnTheMachineSendsTheRunElsewhere(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 1, map[string]string{"a.txt": "a\n"})
	setLoad(t, p.machines[0], 0)
	lendSender(t, p.ibx, p.sender)
	p.sender.InstallProgram(t, "rsync", rsyncStoppedOverThere)

	e := <-p.startRun(t, "touch made-here")

	if e.exit != 0 || !fileExists(filepath.Join(p.checkout, "made-here")) || !strings.Contains(e.stderr, "no other Machine is reachable") {
		t.Errorf("ibx run exited %d with stderr %q, want the command to run on the Sender", e.exit, e.stderr)
	}
	if entries := readLog(t, p.sender, p.ibx); !strings.Contains(entries[0].Error, "exit status 20") {
		t.Errorf("the first attempt failed with %q, want the copy stopped by a signal", entries[0].Error)
	}
}
