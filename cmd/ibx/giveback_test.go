package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

var steamRuns = map[string]any{"programs": []map[string]any{{"pid": 4242, "ppid": 1, "name": "steam"}}}

func setMachine(t *testing.T, ibx string, sender *harness.Sender, m *harness.Machine, setting, value string) {
	t.Helper()
	if exit, stdout, stderr := run(t, sender.Command(ibx, "machine", "set", m.Name, setting, value)); exit != 0 {
		t.Fatalf("ibx machine set %s %s %q exited %d: %s%s", m.Name, setting, value, exit, stdout, stderr)
	}
}

func waitForLowPriority(t *testing.T, m *harness.Machine, pattern string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		nice := m.Exec(t, "for p in $(pgrep -f "+shellQuote(pattern)+"); do cut -d' ' -f19 /proc/$p/stat; done")
		if strings.TrimSpace(nice) == "19" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited 30s for %q on %s to reach nice 19; it has %q", pattern, m.Name, nice)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func TestARunThatIsntRepeatableFinishesAtLowPriorityWhenAListedProgramStarts(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 1, map[string]string{
		"work.sh": "while [ ! -e /tmp/go ]; do sleep 0.2; done; cut -d' ' -f19 /proc/self/stat; ionice -p $$\n",
	})
	m := p.machines[0]
	setMachine(t, p.ibx, p.sender, m, "not_while_running", "steam")

	done := p.startRun(t, "bash work.sh")
	waitForProcess(t, m, "bash [w]ork.sh")
	setRuleReadings(t, m, 0, steamRuns)
	waitForLowPriority(t, m, "bash [w]ork.sh")
	m.Exec(t, "touch /tmp/go")

	e := <-done
	if e.exit != 0 || e.stdout != "19\nidle\n" {
		t.Errorf("ibx run exited %d with stdout %q, want 0 and nice 19 in the idle I/O class\nstderr %q", e.exit, e.stdout, e.stderr)
	}
	if !strings.Contains(e.stderr, "steam") || !strings.Contains(e.stderr, "continues at low CPU and I/O priority") {
		t.Errorf("stderr %q doesn't say that steam started and the Run continued at low priority", e.stderr)
	}
}

func TestARepeatableRunMovesToAnotherMachineWhenAListedProgramStarts(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 2, map[string]string{
		"work.sh":  waitingScript,
		"ibx.toml": "[commands.\"bash work.sh\"]\nrepeatable = true\n",
	})
	first, second := p.machines[0], p.machines[1]
	setLoad(t, first, 0)
	setLoad(t, second, 4)
	setMachine(t, p.ibx, p.sender, first, "not_while_running", "steam")
	second.Exec(t, "touch /tmp/go")

	done := p.startRun(t, "bash work.sh")
	waitForProcess(t, first, "bash [w]ork.sh")
	setRuleReadings(t, first, 0, steamRuns)

	var e ended
	select {
	case e = <-done:
	case <-time.After(60 * time.Second):
		first.Exec(t, "touch /tmp/go")
		e = <-done
		t.Fatalf("the Run stayed on %s for a minute after steam started there; it exited %d\nstdout %q\nstderr %q", first.Name, e.exit, e.stdout, e.stderr)
	}
	if want := "ran on " + second.Name + "\ndone\n"; e.exit != 0 || !strings.HasSuffix(e.stdout, want) {
		t.Fatalf("ibx run exited %d with stdout %q, want 0 and a result from %s\nstderr %q", e.exit, e.stdout, second.Name, e.stderr)
	}
	if !strings.Contains(e.stderr, "steam") || !strings.Contains(e.stderr, "again on "+second.Name) {
		t.Errorf("stderr %q doesn't say that steam started and the Run started again on %s", e.stderr, second.Name)
	}
	if left := first.Exec(t, "pgrep -f -a 'bash [w]ork.sh' || true"); left != "" {
		t.Errorf("the moved Run still runs on %s:\n%s", first.Name, left)
	}

	runIn(t, p.ibx, p.sender, p.checkout, "true")
	if _, err := os.Stat(filepath.Join(p.checkout, "made-on-"+first.Name)); err == nil {
		t.Errorf("a file from the moved Run on %s came back to the Checkout", first.Name)
	}

	var attempts []logEntry
	for _, entry := range readLog(t, p.sender, p.ibx) {
		if entry.Command == "bash work.sh" || entry.Command == "true" {
			attempts = append(attempts, entry)
		}
	}
	if len(attempts) != 3 {
		t.Fatalf("the log has %d entries, want the moved attempt, the next one and the later Run: %+v", len(attempts), attempts)
	}
	moved, again, later := attempts[0], attempts[1], attempts[2]
	if !moved.Moved || moved.Machine != first.Name {
		t.Errorf("the first attempt %+v isn't logged as moved from %s", moved, first.Name)
	}
	if again.Machine != second.Name || again.Repeats != moved.Run {
		t.Errorf("the second attempt %+v isn't logged as repeating %s on %s", again, moved.Run, second.Name)
	}
	if later.Machine != second.Name || !strings.Contains(later.Reason, first.Name+" is running steam") {
		t.Errorf("a Run while steam runs went to %s with the reason %q, want %s and a reason naming steam", later.Machine, later.Reason, second.Name)
	}
}
