package main_test

import (
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

func TestTheLogRecordsTheMemoryEachRunUsed(t *testing.T) {
	t.Parallel()
	ibx, _, sender := newPoolOfOne(t)
	checkout := sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})

	runIn(t, ibx, sender, checkout, "big=$(head -c 41943040 /dev/zero | tr '\\0' a); sleep 1.5; echo ${#big}")

	entries := readLog(t, sender, ibx)
	if got := entries[len(entries)-1].Memory; got < 40<<20 || got > 1<<30 {
		t.Errorf("the log recorded %d bytes of peak memory for a Run that held 40 MiB in a shell variable, want between 40 MiB and 1 GiB", got)
	}
}

type fullMachine struct {
	ibx      string
	machine  *harness.Machine
	sender   *harness.Sender
	checkout string
	hold     *started
	waiting  *started
}

func newFullMachine(t *testing.T, files map[string]string, before ...string) *fullMachine {
	t.Helper()
	ibx, m, sender := newPoolOfOne(t)
	f := &fullMachine{ibx: ibx, machine: m, sender: sender, checkout: sender.NewCheckout(t, files)}
	for _, command := range before {
		runIn(t, ibx, sender, f.checkout, command)
	}
	setReadings(t, m, map[string]any{
		"cpu":    map[string]any{"cores": 1, "busy": 0, "total": 1},
		"load":   map[string]any{"average": 0},
		"memory": map[string]any{"total": 16 << 30, "available": 12 << 30},
	})
	f.hold = startRun(t, ibx, sender, f.checkout, "touch ~/holding; while [ ! -e ~/go ]; do sleep 0.2; done")
	t.Cleanup(func() { m.Exec(t, "touch ~/go"); f.hold.wait(t, 30*time.Second) })
	waitUntil(t, "the first Run to start", 30*time.Second, func() bool {
		return strings.TrimSpace(m.Exec(t, "test -e ~/holding && echo yes || echo no")) == "yes"
	})
	f.waiting = startRun(t, ibx, sender, f.checkout, "echo waited")
	waitUntil(t, "a Run to wait in the Queue", 30*time.Second, func() bool {
		id, _ := waitingRun(t, ibx, sender, "echo waited")
		return id != ""
	})
	return f
}

func (f *fullMachine) runSkipsTheQueue(t *testing.T, command, want string) {
	t.Helper()
	cmd := f.sender.Command(f.ibx, "run", command)
	cmd.Dir = f.checkout
	exit, stdout, stderr := run(t, cmd)
	if exit != 0 || stdout != want {
		t.Fatalf("the short command exited %d with stdout %q and stderr %q, want 0 and %q", exit, stdout, stderr, want)
	}
	if !f.waiting.running() {
		t.Errorf("the Run waiting in the Queue ended before the Machine had room; stderr %q", f.waiting.stderr.String())
	}
	entries := readLog(t, f.sender, f.ibx)
	if e := entries[len(entries)-1]; e.Command != command || !strings.Contains(e.Reason, "short") {
		t.Errorf("the log's last entry is %q with the reason %q, want the short command with a reason that says it is short", e.Command, e.Reason)
	}
}

func TestACommandTheProjectMarksShortSkipsTheQueue(t *testing.T) {
	t.Parallel()
	f := newFullMachine(t, map[string]string{"a.txt": "a\n", "ibx.toml": "[commands.cat]\nshort = true\n"})
	f.runSkipsTheQueue(t, "cat a.txt", "a\n")
}

func TestACommandWhoseEarlierRunsTookUnderTenSecondsSkipsTheQueue(t *testing.T) {
	t.Parallel()
	f := newFullMachine(t, map[string]string{"a.txt": "a\n"}, "cat a.txt", "cat a.txt", "cat a.txt")
	f.runSkipsTheQueue(t, "cat a.txt", "a\n")
}

func TestACommandWithTooFewEarlierRunsWaitsInTheQueue(t *testing.T) {
	t.Parallel()
	f := newFullMachine(t, map[string]string{"a.txt": "a\n"}, "cat a.txt", "cat a.txt")
	r := startRun(t, f.ibx, f.sender, f.checkout, "cat a.txt")
	waitUntil(t, "the Run to wait in the Queue", 30*time.Second, func() bool {
		id, _ := waitingRun(t, f.ibx, f.sender, "cat a.txt")
		return id != ""
	})
	if !r.running() {
		t.Errorf("a command with two earlier Runs ended while the Machine was full; stderr %q", r.stderr.String())
	}
}

func TestTheMemoryNeedComesFromEarlierRunsBeforeTheProjectSetting(t *testing.T) {
	t.Parallel()
	p := newTwoMachines(t)
	roomy, other := p.machines[0], p.machines[1]
	write(t, p.checkout, "ibx.toml", "memory = \"8G\"\n")
	machine := func(cores, available int) map[string]any {
		return map[string]any{
			"cpu":    map[string]any{"cores": cores, "busy": 0, "total": 1},
			"load":   map[string]any{"average": 0},
			"memory": map[string]any{"total": 16 << 30, "available": available},
		}
	}
	command := "big=$(head -c 41943040 /dev/zero | tr '\\0' a); sleep 1.5; echo ${#big}"
	runOnce := func() logEntry {
		t.Helper()
		runIn(t, p.ibx, p.sender, p.checkout, command)
		entries := readLog(t, p.sender, p.ibx)
		return entries[len(entries)-1]
	}
	setReadings(t, roomy, machine(8, 12<<30))
	setReadings(t, other, machine(4, 12<<30))
	runOnce()

	setReadings(t, roomy, machine(8, 20<<20))
	if e := runOnce(); e.Machine != other.Name || !strings.Contains(e.Reason, roomy.Name+" has 20 MiB of memory free") {
		t.Errorf("the Run went to %s with the reason %q, want %s, since %s has less memory free than earlier Runs used", e.Machine, e.Reason, other.Name, roomy.Name)
	}

	setReadings(t, roomy, machine(8, 2<<30))
	if e := runOnce(); e.Machine != roomy.Name {
		t.Errorf("the Run went to %s with the reason %q, want %s, which has more memory free than earlier Runs used, though less than the Project's 8G", e.Machine, e.Reason, roomy.Name)
	}
}
