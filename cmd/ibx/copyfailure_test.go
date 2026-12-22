package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

const manyTimes = 1000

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
