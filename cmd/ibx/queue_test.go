package main_test

import (
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

type queued struct {
	ibx      string
	machine  *harness.Machine
	sender   *harness.Sender
	checkout string
}

func newQueued(t *testing.T, files map[string]string) *queued {
	t.Helper()
	ibx, m, sender := newPoolOfOne(t)
	q := &queued{ibx: ibx, machine: m, sender: sender, checkout: sender.NewCheckout(t, files)}
	q.set(t, sender, "run_limit", "1")
	return q
}

func (q *queued) set(t *testing.T, s *harness.Sender, setting, value string) {
	t.Helper()
	if exit, stdout, stderr := run(t, s.Command(q.ibx, "machine", "set", q.machine.Name, setting, value)); exit != 0 {
		t.Fatalf("ibx machine set %s %q exited %d: %s%s", setting, value, exit, stdout, stderr)
	}
}

type output struct {
	mu sync.Mutex
	b  strings.Builder
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

type started struct {
	cmd    *exec.Cmd
	stdout output
	stderr output
	ended  chan struct{}
	exit   int
}

func startRun(t *testing.T, ibx string, s *harness.Sender, dir, command string) *started {
	t.Helper()
	r := &started{cmd: s.Command(ibx, "run", command), ended: make(chan struct{})}
	r.cmd.Dir = dir
	r.cmd.Stdout = &r.stdout
	r.cmd.Stderr = &r.stderr
	if err := r.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = r.cmd.Wait()
		r.exit = r.cmd.ProcessState.ExitCode()
		close(r.ended)
	}()
	t.Cleanup(func() { _ = r.cmd.Process.Kill(); <-r.ended })
	return r
}

func (r *started) wait(t *testing.T, within time.Duration) int {
	t.Helper()
	select {
	case <-r.ended:
		return r.exit
	case <-time.After(within):
		t.Fatalf("the Run %q didn't end within %s; stderr so far %q", strings.Join(r.cmd.Args, " "), within, r.stderr.String())
	}
	return 0
}

func (r *started) running() bool {
	select {
	case <-r.ended:
		return false
	default:
		return true
	}
}

func holdMachine(t *testing.T, q *queued) *started {
	t.Helper()
	hold := startRun(t, q.ibx, q.sender, q.checkout, "touch ~/holding; while [ ! -e ~/go ]; do sleep 0.2; done")
	waitUntil(t, "the first Run to start", 30*time.Second, func() bool {
		return strings.TrimSpace(q.machine.Exec(t, "test -e ~/holding && echo yes || echo no")) == "yes"
	})
	return hold
}

func queueLines(t *testing.T, ibx string, s *harness.Sender) []string {
	t.Helper()
	exit, stdout, stderr := run(t, s.Command(ibx, "queue"))
	if exit != 0 {
		t.Fatalf("ibx queue exited %d: %s", exit, stderr)
	}
	return strings.Split(strings.TrimSpace(stdout), "\n")
}

func waitingRun(t *testing.T, ibx string, s *harness.Sender, command string) (id string, position string) {
	t.Helper()
	for _, line := range queueLines(t, ibx, s) {
		fields := strings.Split(line, "\t")
		if len(fields) >= 6 && fields[len(fields)-1] == command {
			return fields[2], fields[1]
		}
	}
	return "", ""
}

func TestARunWaitsForAFullMachineWithAStatusLine(t *testing.T) {
	t.Parallel()
	q := newQueued(t, map[string]string{"a.txt": "a\n"})
	hold := holdMachine(t, q)

	second := startRun(t, q.ibx, q.sender, q.checkout, "echo second")
	waitUntil(t, "a status line", 30*time.Second, func() bool { return strings.Contains(second.stderr.String(), "Queue") })
	time.Sleep(2 * time.Second)
	if !second.running() {
		t.Fatalf("the second Run ended while the Machine was full; stdout %q stderr %q", second.stdout.String(), second.stderr.String())
	}
	status := second.stderr.String()
	if !hasIBXPrefix(status) || !strings.Contains(status, "number 1 in the Queue") || !strings.Contains(status, "limit of 1 Run") {
		t.Errorf("the waiting Run printed %q, want an ibx: status line with its position and the Machine's Run limit", status)
	}

	q.machine.Exec(t, "touch ~/go")
	if exit := second.wait(t, 60*time.Second); exit != 0 || second.stdout.String() != "second\n" {
		t.Errorf("the second Run exited %d with stdout %q and stderr %q, want 0 and second", exit, second.stdout.String(), second.stderr.String())
	}
	if exit := hold.wait(t, 30*time.Second); exit != 0 {
		t.Errorf("the first Run exited %d, want 0", exit)
	}
}

func TestAfterTheWaitLimitARunGoesToAFullMachineWithEnoughMemory(t *testing.T) {
	t.Parallel()
	p := newTwoMachines(t)
	short, loaded := p.machines[0], p.machines[1]
	oneCore := func(available int) map[string]any {
		return map[string]any{
			"cpu":    map[string]any{"cores": 1, "busy": 0, "total": 1},
			"load":   map[string]any{"average": 0},
			"memory": map[string]any{"total": 16 << 30, "available": available},
		}
	}
	setReadings(t, loaded, oneCore(12<<30))
	if exit, stdout, stderr := run(t, p.sender.Command(p.ibx, "machine", "pause", short.Name)); exit != 0 {
		t.Fatalf("ibx machine pause exited %d: %s%s", exit, stdout, stderr)
	}
	hold := startRun(t, p.ibx, p.sender, p.checkout, "touch ~/holding; while [ ! -e ~/go ]; do sleep 0.2; done")
	t.Cleanup(func() { loaded.Exec(t, "touch ~/go"); hold.wait(t, 30*time.Second) })
	waitUntil(t, "the first Run to start", 30*time.Second, func() bool {
		return strings.TrimSpace(loaded.Exec(t, "test -e ~/holding && echo yes || echo no")) == "yes"
	})
	if exit, stdout, stderr := run(t, p.sender.Command(p.ibx, "machine", "resume", short.Name)); exit != 0 {
		t.Fatalf("ibx machine resume exited %d: %s%s", exit, stdout, stderr)
	}
	setReadings(t, short, oneCore(2<<30))
	write(t, p.checkout, "ibx.toml", "wait_limit = \"3s\"\nmemory = \"4G\"\n")

	cmd := p.sender.Command(p.ibx, "run", "cat a.txt")
	cmd.Dir = p.checkout
	begun := time.Now()
	exit, stdout, stderr := run(t, cmd)
	if exit != 0 || stdout != "a\n" {
		t.Fatalf("the Run exited %d with stdout %q and stderr %q, want 0 and a", exit, stdout, stderr)
	}
	if waited := time.Since(begun); waited < 3*time.Second {
		t.Errorf("the Run ended after %s, before the wait limit of 3s", waited)
	}
	if !strings.Contains(stderr, "ibx: ") || !strings.Contains(stderr, loaded.Name+" is full") || !strings.Contains(stderr, "number 1 in the Queue") {
		t.Errorf("the Run printed %q, want a status line saying it is first in the Queue and %s is full", stderr, loaded.Name)
	}
	entries := readLog(t, p.sender, p.ibx)
	if e := entries[len(entries)-1]; e.Machine != loaded.Name || !strings.Contains(e.Reason, "wait limit") {
		t.Errorf("the Run went to %s with the reason %q, want %s, the only Machine with enough memory, after the wait limit", e.Machine, e.Reason, loaded.Name)
	}
}

func TestARunKeepsWaitingPastTheWaitLimitRatherThanBreakAnAvailabilityRule(t *testing.T) {
	t.Parallel()
	ibx, m, sender := newPoolOfOne(t)
	checkout := sender.NewCheckout(t, map[string]string{"a.txt": "a\n", "ibx.toml": "wait_limit = \"1s\"\n"})
	setRuleReadings(t, m, 0, nil)
	if exit, stdout, stderr := run(t, sender.Command(ibx, "machine", "set", m.Name, "only_when_idle", "true")); exit != 0 {
		t.Fatalf("ibx machine set exited %d: %s%s", exit, stdout, stderr)
	}

	r := startRun(t, ibx, sender, checkout, "cat a.txt")
	time.Sleep(5 * time.Second)
	if !r.running() {
		t.Fatalf("the Run ended past the wait limit though the only Machine is in use; stdout %q stderr %q", r.stdout.String(), r.stderr.String())
	}
	if status := r.stderr.String(); !strings.Contains(status, "only_when_idle") {
		t.Errorf("the waiting Run printed %q, want a status line naming only_when_idle", status)
	}
	if exit, stdout, stderr := run(t, sender.Command(ibx, "machine", "set", m.Name, "only_when_idle", "false")); exit != 0 {
		t.Fatalf("ibx machine set exited %d: %s%s", exit, stdout, stderr)
	}
	if exit := r.wait(t, 30*time.Second); exit != 0 || r.stdout.String() != "a\n" {
		t.Errorf("the Run exited %d with stdout %q and stderr %q, want 0 and a once the rule was off", exit, r.stdout.String(), r.stderr.String())
	}
}

func TestTwoSendersRunsWaitingForOneMachineStartInArrivalOrder(t *testing.T) {
	t.Parallel()
	q := newQueued(t, map[string]string{"a.txt": "a\n"})
	other := harness.NewSender(t, q.machine)
	other.AddMachine(t, q.ibx, q.machine)
	otherCheckout := other.NewCheckout(t, map[string]string{"b.txt": "b\n"})
	hold := holdMachine(t, q)

	first := startRun(t, q.ibx, other, otherCheckout, "echo first >> ~/order")
	waitUntil(t, "the other Sender's Run to wait", 30*time.Second, func() bool {
		id, _ := waitingRun(t, q.ibx, q.sender, "echo first >> ~/order")
		return id != ""
	})
	second := startRun(t, q.ibx, q.sender, q.checkout, "echo second >> ~/order")
	waitUntil(t, "this Sender's Run to wait", 30*time.Second, func() bool {
		id, _ := waitingRun(t, q.ibx, q.sender, "echo second >> ~/order")
		return id != ""
	})

	q.machine.Exec(t, "touch ~/go")
	for _, r := range []*started{hold, first, second} {
		if exit := r.wait(t, 60*time.Second); exit != 0 {
			t.Errorf("%q exited %d: %s", strings.Join(r.cmd.Args, " "), exit, r.stderr.String())
		}
	}
	if order := q.machine.Exec(t, "cat ~/order"); order != "first\nsecond\n" {
		t.Errorf("the waiting Runs wrote %q, want first then second, in the order they arrived", order)
	}
}

func TestAPersonListsTheQueueAndMovesARun(t *testing.T) {
	t.Parallel()
	q := newQueued(t, map[string]string{"a.txt": "a\n"})
	hold := holdMachine(t, q)
	var runs []*started
	for _, word := range []string{"early", "late"} {
		command := "echo " + word + " >> ~/order"
		runs = append(runs, startRun(t, q.ibx, q.sender, q.checkout, command))
		waitUntil(t, "the Run "+word+" to wait", 30*time.Second, func() bool {
			id, _ := waitingRun(t, q.ibx, q.sender, command)
			return id != ""
		})
	}

	late, position := waitingRun(t, q.ibx, q.sender, "echo late >> ~/order")
	if position != "2" {
		t.Errorf("ibx queue put the later Run at %q, want 2:\n%s", position, strings.Join(queueLines(t, q.ibx, q.sender), "\n"))
	}
	if lines := queueLines(t, q.ibx, q.sender); !strings.HasPrefix(lines[0], q.machine.Name+"\t1\t") {
		t.Errorf("ibx queue printed %q, want the Machine and position first", lines)
	}
	if exit, stdout, stderr := run(t, q.sender.Command(q.ibx, "queue", "move", late, "1")); exit != 0 {
		t.Fatalf("ibx queue move exited %d: %s%s", exit, stdout, stderr)
	}
	if _, position := waitingRun(t, q.ibx, q.sender, "echo late >> ~/order"); position != "1" {
		t.Errorf("the moved Run is at %q, want 1", position)
	}
	if exit, _, stderr := run(t, q.sender.Command(q.ibx, "queue", "move", "0123abcd", "1")); exit != ibxFailure || !strings.Contains(stderr, "0123abcd") {
		t.Errorf("moving a Run that isn't waiting exited %d with %q, want %d and a message naming it", exit, stderr, ibxFailure)
	}

	q.machine.Exec(t, "touch ~/go")
	for _, r := range append([]*started{hold}, runs...) {
		if exit := r.wait(t, 60*time.Second); exit != 0 {
			t.Errorf("%q exited %d: %s", strings.Join(r.cmd.Args, " "), exit, r.stderr.String())
		}
	}
	if order := q.machine.Exec(t, "cat ~/order"); order != "late\nearly\n" {
		t.Errorf("the waiting Runs wrote %q, want late first, as the person moved it", order)
	}
}
