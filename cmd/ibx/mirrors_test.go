package main_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

const machineState = "~/.local/state/ibx-dev"

func newPoolOfOne(t *testing.T) (string, *harness.Machine, *harness.Sender) {
	t.Helper()
	return newPool(t, harness.BuildTestIBX(t))
}

func newPool(t *testing.T, ibx string) (string, *harness.Machine, *harness.Sender) {
	t.Helper()
	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)
	if out, err := sender.Command(ibx, "machine", "add", m.Name).CombinedOutput(); err != nil {
		t.Fatalf("ibx machine add: %v\n%s", err, out)
	}
	return ibx, m, sender
}

func runIn(t *testing.T, ibx string, sender *harness.Sender, dir, command string) {
	t.Helper()
	cmd := sender.Command(ibx, "run", command)
	cmd.Dir = dir
	if exit, stdout, stderr := run(t, cmd); exit != 0 {
		t.Fatalf("ibx run %q in %s exited %d\nstdout %q\nstderr %q", command, dir, exit, stdout, stderr)
	}
}

func hasMirror(t *testing.T, m *harness.Machine, checkout string) bool {
	t.Helper()
	return strings.TrimSpace(m.Exec(t, "test -d "+machineState+"/mirrors"+checkout+" && echo yes || echo no")) == "yes"
}

func TestMirrorOfADeletedCheckoutIsDeleted(t *testing.T) {
	ibx, m, sender := newPoolOfOne(t)
	gone := sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})
	kept := sender.NewCheckout(t, map[string]string{"b.txt": "b\n"})
	runIn(t, ibx, sender, gone, "true")
	runIn(t, ibx, sender, kept, "true")
	if !hasMirror(t, m, gone) {
		t.Fatalf("the Machine has no Mirror of %s after a Run there", gone)
	}

	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	runIn(t, ibx, sender, kept, "true")

	if hasMirror(t, m, gone) {
		t.Errorf("the Mirror of the deleted Checkout %s is still on the Machine", gone)
	}
	if !hasMirror(t, m, kept) {
		t.Errorf("the Mirror of %s, whose Checkout still exists, is gone", kept)
	}
}

func setReadings(t *testing.T, m *harness.Machine, readings map[string]any) {
	t.Helper()
	data, err := json.Marshal(readings)
	if err != nil {
		t.Fatal(err)
	}
	m.Exec(t, "mkdir -p "+machineState+" && printf '%s' '"+string(data)+"' > "+machineState+"/test-readings.json")
}

func TestMirrorUnusedFor14DaysIsDeleted(t *testing.T) {
	ibx, m, sender := newPoolOfOne(t)
	old := sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})
	used := sender.NewCheckout(t, map[string]string{"b.txt": "b\n"})
	start := time.Now()
	runIn(t, ibx, sender, old, "true")

	setReadings(t, m, map[string]any{"now": start.Add(13 * 24 * time.Hour)})
	runIn(t, ibx, sender, used, "true")
	if !hasMirror(t, m, old) {
		t.Fatalf("the Mirror of %s was deleted after 13 days unused", old)
	}

	setReadings(t, m, map[string]any{"now": start.Add(15 * 24 * time.Hour)})
	runIn(t, ibx, sender, used, "true")
	if hasMirror(t, m, old) {
		t.Errorf("the Mirror of %s is still on the Machine after 15 days unused", old)
	}
	if !hasMirror(t, m, used) {
		t.Errorf("the Mirror of %s, used 2 days ago, is gone", used)
	}
}

func TestBelowTenPercentFreeTheOldestMirrorsNotInUseAreDeleted(t *testing.T) {
	ibx, m, sender := newPoolOfOne(t)
	busy := sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})
	idle := sender.NewCheckout(t, map[string]string{"b.txt": "b\n"})
	current := sender.NewCheckout(t, map[string]string{"c.txt": "c\n"})
	for _, checkout := range []string{busy, idle, current} {
		runIn(t, ibx, sender, checkout, "true")
	}

	long := sender.Command(ibx, "run", "touch ~/started; sleep 30")
	long.Dir = busy
	if err := long.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = long.Process.Kill(); _ = long.Wait() })
	deadline := time.Now().Add(10 * time.Second)
	for strings.TrimSpace(m.Exec(t, "test -e ~/started && echo yes || echo no")) != "yes" {
		if time.Now().After(deadline) {
			t.Fatal("the long Run did not start within 10 seconds")
		}
		time.Sleep(100 * time.Millisecond)
	}

	setReadings(t, m, map[string]any{"disk": map[string]uint64{"total": 1000, "free": 50}})
	runIn(t, ibx, sender, current, "true")

	if !hasMirror(t, m, busy) {
		t.Errorf("the Mirror of %s was deleted while a Run was under way in it", busy)
	}
	if hasMirror(t, m, idle) {
		t.Errorf("the Mirror of %s, not in use, is still on the Machine with 5%% free", idle)
	}
	if !hasMirror(t, m, current) {
		t.Errorf("the Mirror of %s was deleted under its own Run", current)
	}
}

func TestOnlyATestBuildReadsTestReadings(t *testing.T) {
	ibx, m, sender := newPool(t, harness.BuildIBX(t, ""))
	old := sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})
	used := sender.NewCheckout(t, map[string]string{"b.txt": "b\n"})
	runIn(t, ibx, sender, old, "true")

	setReadings(t, m, map[string]any{"now": time.Now().Add(15 * 24 * time.Hour)})
	runIn(t, ibx, sender, used, "true")

	if !hasMirror(t, m, old) {
		t.Errorf("a build without test readings deleted the Mirror of %s, used moments ago", old)
	}
}
