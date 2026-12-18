package main_test

import (
	"strings"
	"testing"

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
	cut.Cut(t)

	e := p.runOnce(t)
	if e.Machine != other.Name || !strings.Contains(e.Reason, cut.Name+" is unreachable") {
		t.Errorf("the Run went to %s with the reason %q, want %s and a reason that says %s is unreachable", e.Machine, e.Reason, other.Name, cut.Name)
	}
}
