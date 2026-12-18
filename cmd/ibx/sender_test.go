package main_test

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

type senderOnly struct {
	ibx      string
	sender   *harness.Sender
	checkout string
}

func newSenderOnly(t *testing.T) *senderOnly {
	t.Helper()
	sender := harness.NewSender(t)
	return &senderOnly{ibx: harness.BuildIBX(t, ""), sender: sender, checkout: sender.NewCheckout(t, map[string]string{"a.txt": "a\n", "pkg/b.txt": "b\n"})}
}

func (s *senderOnly) ibxRun(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	cmd := s.sender.Command(s.ibx, append([]string{"run"}, args...)...)
	cmd.Dir = dir
	return run(t, cmd)
}

func (s *senderOnly) start(t *testing.T, command string) *exec.Cmd {
	t.Helper()
	cmd := s.sender.Command(s.ibx, "run", command)
	cmd.Dir = s.checkout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return cmd
}

func hostProcesses(t *testing.T, pattern string) string {
	t.Helper()
	out, _ := exec.Command("pgrep", "-f", "-a", "^"+pattern).Output()
	var lines []string
	for line := range strings.Lines(string(out)) {
		if !strings.Contains(line, "pgrep") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "")
}

func waitUntil(t *testing.T, what string, within time.Duration, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("waited %s for %s", within, what)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func uniqueSleep(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("sleep %d.%d", 1000+time.Now().UnixNano()%1000, os.Getpid())
}

func TestTheSenderIsInThePoolWithoutBeingAdded(t *testing.T) {
	t.Parallel()
	s := newSenderOnly(t)

	exit, list, stderr := run(t, s.sender.Command(s.ibx, "machine", "list"))
	if exit != 0 || list != s.sender.Name+"\n" {
		t.Errorf("ibx machine list exited %d and printed %q, want the Sender %q\nstderr %q", exit, list, s.sender.Name, stderr)
	}
}

func TestARunOnTheSenderRunsInTheRealCheckout(t *testing.T) {
	t.Parallel()
	s := newSenderOnly(t)
	write(t, s.checkout, "a.txt", "changed, not committed\n")
	sub := filepath.Join(s.checkout, "pkg")

	exit, stdout, stderr := s.ibxRun(t, sub, "pwd; cat ../a.txt; echo to-stderr >&2; echo made > made.txt; exit 3")

	if exit != 3 || stdout != sub+"\nchanged, not committed\n" || stderr != "to-stderr\n" {
		t.Errorf("exited %d with stdout %q and stderr %q, want 3, the real subfolder %s with the uncommitted file, and %q", exit, stdout, stderr, sub, "to-stderr\n")
	}
	if data, err := os.ReadFile(filepath.Join(sub, "made.txt")); err != nil || string(data) != "made\n" {
		t.Errorf("the file the Run made is %q (%v), want it in the real Checkout", data, err)
	}
	if mirrors := filepath.Join(s.sender.Home, ".local", "state", "ibx-dev", "mirrors"); fileExists(mirrors) {
		t.Errorf("the Sender has a mirror folder %s, want no Mirror for a Run in the real Checkout", mirrors)
	}
	entries := readLog(t, s.sender, s.ibx)
	e := entries[len(entries)-1]
	if e.Kind != "run" || e.Machine != s.sender.Name || e.Reason == "" || e.Timing == nil || e.Timing.Push != 0 || e.Timing.Return != 0 {
		t.Errorf("the log entry %+v, want a Run on %s with a reason and no time spent syncing", e, s.sender.Name)
	}
}

func TestASandboxedCallIsHandedBackRatherThanRunOnTheSender(t *testing.T) {
	t.Parallel()
	s := newSenderOnly(t)

	exit, stdout, stderr := s.ibxRun(t, s.checkout, "--agent", "codex", "--sandboxed", "touch ran-here")

	if exit != ibxFailure || stdout != "" || !strings.Contains(stderr, "IBX_LOCAL=") || !strings.Contains(stderr, "touch ran-here") {
		t.Errorf("exited %d with stdout %q and stderr %q, want %d and the command handed back with an IBX_LOCAL reason", exit, stdout, stderr, ibxFailure)
	}
	if fileExists(filepath.Join(s.checkout, "ran-here")) {
		t.Error("the sandboxed command ran on the Sender")
	}
}

func TestTheSameCommandRejoinsARunOnTheSender(t *testing.T) {
	t.Parallel()
	s := newSenderOnly(t)
	command := "echo pid=$$; for i in 1 2 3 4; do echo $i; sleep 1; done; exit 3"

	cmd := s.sender.Command(s.ibx, "run", command)
	cmd.Dir = s.checkout
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	first, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("ibx run printed no first line: %v", err)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()

	exit, stdout, stderr := s.ibxRun(t, s.checkout, command)
	if exit != 3 || stdout != first+"1\n2\n3\n4\n" || !strings.Contains(stderr, "Rejoined") {
		t.Errorf("exited %d with stdout %q and stderr %q, want 3 and the whole output of the Run that printed %q", exit, stdout, stderr, first)
	}
}

func TestStopEndsARunOnTheSenderAndItShowsInTheSendersReport(t *testing.T) {
	t.Parallel()
	s := newSenderOnly(t)
	sleep := uniqueSleep(t)
	done := make(chan struct{})
	var exit int
	go func() {
		defer close(done)
		exit, _, _ = s.ibxRun(t, s.checkout, "("+sleep+" &); "+sleep)
	}()
	waitUntil(t, "the Run to start", 30*time.Second, func() bool { return hostProcesses(t, sleep) != "" })

	runsExit, runs, runsErr := run(t, s.sender.Command(s.ibx, "runs"))
	fields := strings.Split(strings.TrimSpace(runs), "\t")
	if runsExit != 0 || len(fields) != 4 || fields[0] != s.sender.Name || fields[2] != "running" {
		t.Fatalf("ibx runs exited %d and printed %q, want one running Run on %s\nstderr %q", runsExit, runs, s.sender.Name, runsErr)
	}
	id := fields[1]
	if held := filepath.Join(s.sender.Home, ".local", "state", "ibx-dev", "runs", id); !fileExists(held) {
		t.Errorf("the Run has no folder at %s, where the helper that other Senders reach over SSH reports from", held)
	}

	if stopExit, _, stopErr := run(t, s.sender.Command(s.ibx, "stop", id)); stopExit != 0 {
		t.Fatalf("ibx stop %s exited %d\nstderr %q", id, stopExit, stopErr)
	}
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("ibx run still waits after ibx stop")
	}
	if exit != 143 {
		t.Errorf("ibx run exited %d, want 143", exit)
	}
	if left := hostProcesses(t, sleep); left != "" {
		t.Errorf("the Run left processes behind:\n%s", left)
	}
}

func TestARunOnTheSenderNobodyWaitsForStopsAfterTheUnattendedLimit(t *testing.T) {
	t.Parallel()
	s := newSenderOnly(t)
	if exit, out, stderr := run(t, s.sender.Command(s.ibx, "machine", "set", s.sender.Name, "unattended_limit", "3s")); exit != 0 {
		t.Fatalf("ibx machine set exited %d: %s%s", exit, out, stderr)
	}
	sleep := uniqueSleep(t)

	cmd := s.start(t, sleep)
	waitUntil(t, "the Run to start", 30*time.Second, func() bool { return hostProcesses(t, sleep) != "" })
	_ = cmd.Process.Kill()
	_ = cmd.Wait()

	waitUntil(t, "the Run to stop", 20*time.Second, func() bool { return hostProcesses(t, sleep) == "" })
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
