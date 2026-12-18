package main_test

import (
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

func setRuleReadings(t *testing.T, m *harness.Machine, load float64, extra map[string]any) {
	t.Helper()
	readings := map[string]any{
		"cpu":    map[string]any{"cores": 8, "busy": 0, "total": 1},
		"load":   map[string]any{"average": load},
		"memory": map[string]any{"total": 16 << 30, "available": 12 << 30},
	}
	for k, v := range extra {
		readings[k] = v
	}
	setReadings(t, m, readings)
}

func (p *twoMachines) set(t *testing.T, m *harness.Machine, setting, value string) {
	t.Helper()
	if exit, stdout, stderr := run(t, p.sender.Command(p.ibx, "machine", "set", m.Name, setting, value)); exit != 0 {
		t.Fatalf("ibx machine set %s %s %q exited %d: %s%s", m.Name, setting, value, exit, stdout, stderr)
	}
}

func TestAvailabilityRulesKeepRunsAway(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setting []string
		extra   map[string]any
		reason  string
	}{
		{
			name:    "only when idle",
			setting: []string{"only_when_idle", "true"},
			reason:  "is in use, and only_when_idle keeps Runs away",
		},
		{
			name:   "only when plugged in, by default on a Machine with a battery",
			extra:  map[string]any{"power": map[string]any{"battery": true, "plugged": false}},
			reason: "is on battery, and only_when_plugged_in keeps Runs away",
		},
		{
			name:    "not while listed programs run",
			setting: []string{"not_while_running", "steam, obs"},
			extra:   map[string]any{"programs": []map[string]any{{"pid": 4242, "ppid": 1, "name": "steam"}}},
			reason:  "is running steam, and not_while_running keeps Runs away",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := newTwoMachines(t)
			ruled, busy := p.machines[0], p.machines[1]
			setRuleReadings(t, ruled, 0, tt.extra)
			setRuleReadings(t, busy, 7, nil)
			if tt.setting != nil {
				p.set(t, ruled, tt.setting[0], tt.setting[1])
			}
			e := p.runOnce(t)
			if e.Machine != busy.Name || !strings.Contains(e.Reason, ruled.Name+" "+tt.reason) {
				t.Errorf("the Run went to %s with the reason %q, want %s and a reason that says %s %s", e.Machine, e.Reason, busy.Name, ruled.Name, tt.reason)
			}
		})
	}
}

func TestALowPriorityMachineRunsAtLowPriority(t *testing.T) {
	t.Parallel()

	ibx, m, sender := newPoolOfOne(t)
	checkout := sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})
	if exit, stdout, stderr := run(t, sender.Command(ibx, "machine", "set", m.Name, "low_priority", "always")); exit != 0 {
		t.Fatalf("ibx machine set exited %d: %s%s", exit, stdout, stderr)
	}
	cmd := sender.Command(ibx, "run", "cut -d' ' -f19 /proc/self/stat")
	cmd.Dir = checkout
	if exit, stdout, stderr := run(t, cmd); exit != 0 || strings.TrimSpace(stdout) != "19" {
		t.Errorf("the Run printed its nice value %q and exited %d, want 19\n%s", stdout, exit, stderr)
	}
}

func TestTheSenderTakesRunsLastAndAtLowPriorityWhileInUse(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildTestIBX(t)
	sender := harness.NewSender(t)
	exit, stdout, stderr := run(t, sender.Command(ibx, "machine", "settings", sender.Name))
	if exit != 0 {
		t.Fatalf("ibx machine settings exited %d: %s", exit, stderr)
	}
	for _, line := range []string{"only_when_others_are_full while in use", "low_priority while in use", "only_when_plugged_in true"} {
		if !strings.Contains(stdout, line) {
			t.Errorf("the Sender's settings %q lack %q", stdout, line)
		}
	}
}

func TestTheSenderInUseIsPassedOverWhileAnotherMachineHasRoom(t *testing.T) {
	t.Parallel()

	ibx, m, sender := newPoolOfOne(t)
	checkout := sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})
	setRuleReadings(t, m, 6, nil)
	if exit, stdout, stderr := run(t, sender.Command(ibx, "machine", "resume", sender.Name)); exit != 0 {
		t.Fatalf("ibx machine resume exited %d: %s%s", exit, stdout, stderr)
	}
	runIn(t, ibx, sender, checkout, "cat a.txt")
	entries := readLog(t, sender, ibx)
	e := entries[len(entries)-1]
	if e.Machine != m.Name || !strings.Contains(e.Reason, sender.Name+" takes Runs only when the others are full") {
		t.Errorf("the Run went to %s with the reason %q, want %s, since the Sender is in use", e.Machine, e.Reason, m.Name)
	}
}
