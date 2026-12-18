package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

const (
	testLostAfter = "IBX_TEST_LOST_AFTER=10s"
	lostRunExit   = 122
	waitingScript = "echo \"ran on $(hostname)\"; touch \"made-on-$(hostname)\"; while [ ! -e /tmp/go ]; do sleep 0.2; done; echo done\n"
)

type lostPool struct {
	ibx      string
	machines []*harness.Machine
	sender   *harness.Sender
	checkout string
}

func newLostPool(t *testing.T, n int, files map[string]string) *lostPool {
	t.Helper()
	ibx := harness.BuildTestIBX(t)
	machines := harness.StartMachines(t, n)
	sender := harness.NewSender(t, machines...)
	sender.Env = append(sender.Env, testLostAfter)
	for _, m := range machines {
		sender.AddMachine(t, ibx, m)
	}
	return &lostPool{ibx: ibx, machines: machines, sender: sender, checkout: sender.NewCheckout(t, files)}
}

type ended struct {
	exit           int
	stdout, stderr string
}

func (p *lostPool) startRun(t *testing.T, command string) <-chan ended {
	t.Helper()
	done := make(chan ended, 1)
	go func() {
		cmd := p.sender.Command(p.ibx, "run", command)
		cmd.Dir = p.checkout
		var e ended
		e.exit, e.stdout, e.stderr = run(t, cmd)
		done <- e
	}()
	return done
}

func waitForProcess(t *testing.T, m *harness.Machine, pattern string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for m.Exec(t, "pgrep -f "+shellQuote(pattern)+" || true") == "" {
		if time.Now().After(deadline) {
			t.Fatalf("waited 30s for %q on %s", pattern, m.Name)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func pauseUntilDone(t *testing.T, m *harness.Machine, done <-chan ended) (int, string, string) {
	t.Helper()
	m.Pause(t)
	resumed := false
	resume := func() {
		if !resumed {
			resumed = true
			m.Resume(t)
		}
	}
	defer resume()
	select {
	case e := <-done:
		return e.exit, e.stdout, e.stderr
	case <-time.After(90 * time.Second):
		resume()
		e := <-done
		t.Fatalf("ibx run still waited 90 seconds after %s was paused, and exited %d once it was resumed\nstderr %q", m.Name, e.exit, e.stderr)
	}
	return 0, "", ""
}

func TestALostRunThatIsntRepeatableSaysItMayHavePartlyFinished(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 1, map[string]string{"work.sh": waitingScript})
	m := p.machines[0]

	done := p.startRun(t, "bash work.sh")
	waitForProcess(t, m, "bash [w]ork.sh")
	exit, _, stderr := pauseUntilDone(t, m, done)

	if exit != lostRunExit || !hasIBXPrefix(stderr) || !strings.Contains(stderr, "may have partly finished") {
		t.Errorf("ibx run exited %d with stderr %q, want %d and an ibx message that the Run may have partly finished", exit, stderr, lostRunExit)
	}
	entries := readLog(t, p.sender, p.ibx)
	if last := entries[len(entries)-1]; !last.Lost || last.Machine != m.Name {
		t.Errorf("the log entry %+v doesn't record that the Run on %s was lost", last, m.Name)
	}
}

func TestALostRepeatableRunStartsAgainOnAnotherMachine(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 2, map[string]string{
		"work.sh":  waitingScript,
		"ibx.toml": "[commands.\"bash work.sh\"]\nrepeatable = true\n",
	})
	first, second := p.machines[0], p.machines[1]
	setLoad(t, first, 0)
	setLoad(t, second, 4)
	second.Exec(t, "touch /tmp/go")

	done := p.startRun(t, "bash work.sh")
	waitForProcess(t, first, "bash [w]ork.sh")
	exit, stdout, stderr := pauseUntilDone(t, first, done)

	if want := "ran on " + second.Name + "\ndone\n"; exit != 0 || !strings.HasSuffix(stdout, want) {
		t.Fatalf("ibx run exited %d with stdout %q, want 0 and a result from %s\nstderr %q", exit, stdout, second.Name, stderr)
	}
	if !strings.Contains(stderr, "again on "+second.Name) {
		t.Errorf("stderr %q doesn't say that the Run started again on %s", stderr, second.Name)
	}

	setLoad(t, first, 0)
	runIn(t, p.ibx, p.sender, p.checkout, "true")

	if left := first.Exec(t, "pgrep -f -a 'bash [w]ork.sh' || true"); left != "" {
		t.Errorf("the lost copy of the Run still runs on %s:\n%s", first.Name, left)
	}
	if _, err := os.Stat(filepath.Join(p.checkout, "made-on-"+first.Name)); err == nil {
		t.Errorf("a file from the lost copy on %s came back to the Checkout", first.Name)
	}
	if _, err := os.Stat(filepath.Join(p.checkout, "made-on-"+second.Name)); err != nil {
		t.Errorf("the file from the Run on %s didn't come back: %v", second.Name, err)
	}

	var attempts []logEntry
	for _, e := range readLog(t, p.sender, p.ibx) {
		if e.Command == "bash work.sh" {
			attempts = append(attempts, e)
		}
	}
	if len(attempts) != 2 {
		t.Fatalf("the log has %d entries for the command, want both attempts: %+v", len(attempts), attempts)
	}
	lost, again := attempts[0], attempts[1]
	if !lost.Lost || lost.Machine != first.Name {
		t.Errorf("the first attempt %+v isn't logged as lost on %s", lost, first.Name)
	}
	if again.Machine != second.Name || again.Repeats != lost.Run || again.ExitCode == nil || *again.ExitCode != 0 {
		t.Errorf("the second attempt %+v isn't logged as repeating %s on %s with exit code 0", again, lost.Run, second.Name)
	}
}
