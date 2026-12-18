package main_test

import (
	"strings"
	"testing"
	"time"
)

func runID(t *testing.T, s *senderOnly, command string) string {
	t.Helper()
	exit, out, stderr := run(t, s.sender.Command(s.ibx, "runs"))
	if exit != 0 {
		t.Fatalf("ibx runs exited %d\n%s", exit, stderr)
	}
	for line := range strings.Lines(out) {
		if fields := strings.SplitN(strings.TrimRight(line, "\n"), "\t", 4); len(fields) == 4 && fields[3] == command {
			return fields[1]
		}
	}
	t.Fatalf("ibx runs doesn't list %q:\n%s", command, out)
	return ""
}

func TestTheOutputOfARunIsReadWithoutKeepingItAttended(t *testing.T) {
	t.Parallel()
	s := newSenderOnly(t)
	if exit, _, stderr := s.ibxRun(t, s.checkout, "echo finished"); exit != 0 {
		t.Fatalf("the first Run exited %d\n%s", exit, stderr)
	}
	finished := readLog(t, s.sender, s.ibx)[0].Run
	if exit, stdout, stderr := run(t, s.sender.Command(s.ibx, "output", finished)); exit != 0 || stdout != "finished\n" {
		t.Errorf("ibx output of a finished Run exited %d with %q and %q, want its output", exit, stdout, stderr)
	}
	if exit, out, stderr := run(t, s.sender.Command(s.ibx, "machine", "set", s.sender.Name, "unattended_limit", "3s")); exit != 0 {
		t.Fatalf("ibx machine set exited %d: %s%s", exit, out, stderr)
	}
	sleep := uniqueSleep(t)
	command := "echo before; echo complaint >&2; " + sleep
	cmd := s.start(t, command)
	waitUntil(t, "the Run to start", 30*time.Second, func() bool { return hostProcesses(t, sleep) != "" })
	id := runID(t, s, command)
	_ = cmd.Process.Kill()
	_ = cmd.Wait()

	deadline := time.Now().Add(20 * time.Second)
	for hostProcesses(t, sleep) != "" {
		if time.Now().After(deadline) {
			t.Fatal("the Run still goes 20 seconds after its Sender left, so reading its output kept it attended")
		}
		exit, stdout, stderr := run(t, s.sender.Command(s.ibx, "output", id))
		if exit != 0 || stdout != "before\n" || stderr != "complaint\n" {
			t.Fatalf("ibx output exited %d with stdout %q and stderr %q, want the Run's output so far", exit, stdout, stderr)
		}
		time.Sleep(300 * time.Millisecond)
	}

	if exit, _, stderr := run(t, s.sender.Command(s.ibx, "output", "0123abcd")); exit != ibxFailure || !strings.Contains(stderr, "keeps the output") {
		t.Errorf("ibx output of an unknown Run exited %d with %q, want %d and a message", exit, stderr, ibxFailure)
	}
}
