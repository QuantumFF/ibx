package main_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

type twoMachines struct {
	ibx      string
	machines []*harness.Machine
	sender   *harness.Sender
	checkout string
}

func newTwoMachines(t *testing.T) *twoMachines {
	t.Helper()
	ibx := harness.BuildTestIBX(t)
	machines := harness.StartMachines(t, 2)
	sender := harness.NewSender(t, machines...)
	for _, m := range machines {
		sender.AddMachine(t, ibx, m)
	}
	return &twoMachines{ibx: ibx, machines: machines, sender: sender, checkout: sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})}
}

func setLoad(t *testing.T, m *harness.Machine, load float64) {
	t.Helper()
	setReadings(t, m, map[string]any{
		"cpu":    map[string]any{"cores": 8, "busy": 0, "total": 1},
		"load":   map[string]any{"average": load},
		"memory": map[string]any{"total": 16 << 30, "available": 12 << 30},
	})
}

func (p *twoMachines) runOnce(t *testing.T) logEntry {
	t.Helper()
	runIn(t, p.ibx, p.sender, p.checkout, "cat a.txt")
	entries := readLog(t, p.sender, p.ibx)
	return entries[len(entries)-1]
}

func TestARunGoesToTheLessLoadedMachine(t *testing.T) {
	t.Parallel()

	p := newTwoMachines(t)
	busy, free := p.machines[0], p.machines[1]
	setLoad(t, busy, 7)
	setLoad(t, free, 1)

	e := p.runOnce(t)
	if e.Machine != free.Name {
		t.Errorf("the Run went to %s with the reason %q, want the less loaded %s", e.Machine, e.Reason, free.Name)
	}
	if !strings.Contains(e.Reason, "most free room") || !strings.Contains(e.Reason, "7 of 8 cores") {
		t.Errorf("the logged reason %q doesn't say that %s had the most free room, 7 of 8 cores", e.Reason, free.Name)
	}
}

func TestAnUpToDateMirrorWinsACloseCall(t *testing.T) {
	t.Parallel()

	p := newTwoMachines(t)
	first, second := p.machines[0], p.machines[1]
	setLoad(t, first, 7)
	setLoad(t, second, 1)
	if e := p.runOnce(t); e.Machine != second.Name {
		t.Fatalf("the first Run went to %s, want %s", e.Machine, second.Name)
	}

	setLoad(t, first, 1)
	setLoad(t, second, 1.5)
	e := p.runOnce(t)
	if e.Machine != second.Name {
		t.Errorf("the Run went to %s with the reason %q, want %s, whose Mirror is up to date", e.Machine, e.Reason, second.Name)
	}
	if !strings.Contains(e.Reason, "up to date") {
		t.Errorf("the logged reason %q doesn't mention the up-to-date Mirror", e.Reason)
	}
}

func TestAPausedMachineIsNeverChosen(t *testing.T) {
	t.Parallel()

	p := newTwoMachines(t)
	paused, busy := p.machines[0], p.machines[1]
	setLoad(t, paused, 0)
	setLoad(t, busy, 8)
	if exit, stdout, stderr := run(t, p.sender.Command(p.ibx, "machine", "pause", paused.Name)); exit != 0 {
		t.Fatalf("ibx machine pause exited %d: %s%s", exit, stdout, stderr)
	}

	e := p.runOnce(t)
	if e.Machine != busy.Name || !strings.Contains(e.Reason, paused.Name+" is Paused") {
		t.Errorf("the Run went to %s with the reason %q, want %s and a reason that says %s is Paused", e.Machine, e.Reason, busy.Name, paused.Name)
	}
}

func TestAnUnreachableMachineIsSkipped(t *testing.T) {
	t.Parallel()

	p := newTwoMachines(t)
	cut, other := p.machines[0], p.machines[1]
	setLoad(t, cut, 0)
	setLoad(t, other, 8)
	p.sender.NoticeCutsWithin(t, 3*time.Second)
	cut.Cut(t)

	e := p.runOnce(t)
	if e.Machine != other.Name || !strings.Contains(e.Reason, cut.Name+" is unreachable") {
		t.Errorf("the Run went to %s with the reason %q, want %s and a reason that says %s is unreachable", e.Machine, e.Reason, other.Name, cut.Name)
	}
}

func TestAMachineThatDidNotAnswerCostsLaterRunsLessUntilItAnswers(t *testing.T) {
	t.Parallel()

	p := newTwoMachines(t)
	silent, other := p.machines[0], p.machines[1]
	setLoad(t, silent, 0)
	setLoad(t, other, 6)
	silent.Cut(t)

	first, second := p.runOnce(t), p.runOnce(t)

	for _, e := range []logEntry{first, second} {
		if e.Machine != other.Name || !strings.Contains(e.Reason, silent.Name+" is unreachable: no answer within") {
			t.Errorf("the Run went to %s with the reason %q, want %s because %s gave no answer", e.Machine, e.Reason, other.Name, silent.Name)
		}
	}
	if second.Timing.Connect > first.Timing.Connect/2 {
		t.Errorf("the second Run waited %.0f ms for answers and the first %.0f ms, want less than half", second.Timing.Connect, first.Timing.Connect)
	}

	silent.Restore(t)
	deadline := time.Now().Add(time.Minute)
	for p.runOnce(t).Machine != silent.Name {
		if time.Now().After(deadline) {
			t.Fatalf("no Run went to %s within a minute of its network coming back", silent.Name)
		}
	}
	if fileExists(filepath.Join(senderState(p.sender), "silent", silent.Name)) {
		t.Errorf("%s answered, but the Sender still records it as silent", silent.Name)
	}
}

func (p *twoMachines) runAtOnce(t *testing.T, commands ...string) []logEntry {
	t.Helper()
	var wg sync.WaitGroup
	failures := make([]string, len(commands))
	for i, command := range commands {
		wg.Go(func() {
			cmd := p.sender.Command(p.ibx, "run", command)
			cmd.Dir = p.checkout
			if exit, stdout, stderr := run(t, cmd); exit != 0 {
				failures[i] = fmt.Sprintf("ibx run %q exited %d\nstdout %q\nstderr %q", command, exit, stdout, stderr)
			}
		})
	}
	wg.Wait()
	for _, f := range failures {
		if f != "" {
			t.Error(f)
		}
	}
	return readLog(t, p.sender, p.ibx)
}

func machinesUsed(entries []logEntry) map[string]int {
	used := map[string]int{}
	for _, e := range entries {
		used[e.Machine]++
	}
	return used
}

func TestRunsStartedAtOnceSpreadAcrossMachines(t *testing.T) {
	t.Parallel()
	p := newTwoMachines(t)
	for _, m := range p.machines {
		setLoad(t, m, 0)
	}

	entries := p.runAtOnce(t, "sleep 3; echo 1", "sleep 3; echo 2", "sleep 3; echo 3", "sleep 3; echo 4")
	used := machinesUsed(entries)
	for _, m := range p.machines {
		if used[m.Name] == 0 {
			t.Errorf("no Run went to %s; the Runs went %v", m.Name, used)
		}
	}
}

func TestARefusingMachineIsLeftOutOfTheNextChoice(t *testing.T) {
	t.Parallel()
	p := newTwoMachines(t)
	limited, other := p.machines[0], p.machines[1]
	setLoad(t, limited, 0)
	setLoad(t, other, 0)
	if exit, stdout, stderr := run(t, p.sender.Command(p.ibx, "machine", "set", limited.Name, "run_limit", "1")); exit != 0 {
		t.Fatalf("ibx machine set exited %d: %s%s", exit, stdout, stderr)
	}

	entries := p.runAtOnce(t, "sleep 3; echo 1", "sleep 3; echo 2", "sleep 3; echo 3")
	if used := machinesUsed(entries); used[limited.Name] != 1 || used[other.Name] != 2 {
		t.Errorf("the Runs went %v, want 1 on %s, whose limit is 1, and 2 on %s", used, limited.Name, other.Name)
	}
}

func TestAnotherSendersRunsCountTowardsAMachinesLoad(t *testing.T) {
	t.Parallel()
	p := newTwoMachines(t)
	busy, free := p.machines[0], p.machines[1]
	other := harness.NewSender(t, p.machines...)
	for _, m := range p.machines {
		other.AddMachine(t, p.ibx, m)
	}
	otherCheckout := other.NewCheckout(t, map[string]string{"b.txt": "b\n"})
	setLoad(t, busy, 0)
	setLoad(t, free, 8)
	long := other.Command(p.ibx, "run", "touch ~/started; sleep 30")
	long.Dir = otherCheckout
	if err := long.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = long.Process.Kill(); _ = long.Wait() })
	deadline := time.Now().Add(10 * time.Second)
	for strings.TrimSpace(busy.Exec(t, "test -e ~/started && echo yes || echo no")) != "yes" {
		if time.Now().After(deadline) {
			t.Fatalf("the other Sender's Run did not start on %s within 10 seconds", busy.Name)
		}
		time.Sleep(100 * time.Millisecond)
	}

	setLoad(t, free, 0)
	e := p.runOnce(t)
	if e.Machine != free.Name || !strings.Contains(e.Reason, busy.Name+" had 7 of 8 cores") {
		t.Errorf("the Run went to %s with the reason %q, want %s and a reason that counts the other Sender's Run on %s", e.Machine, e.Reason, free.Name, busy.Name)
	}
}
