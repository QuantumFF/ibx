package main_test

import (
	"bufio"
	"strings"
	"testing"
	"time"
)

const rejoinable = "echo pid=$$; for i in 1 2 3 4 5 6; do echo $i; echo err$i >&2; sleep 1; done; exit 3"

func (o *oneMachine) abandon(t *testing.T, command string) string {
	t.Helper()
	cmd := o.sender.Command(o.ibx, "run", command)
	cmd.Dir = o.checkout
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	first, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("ibx run printed no first line: %v", err)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	return first
}

func pidLine(stdout string) string {
	line, _, _ := strings.Cut(stdout, "\n")
	return line + "\n"
}

func TestTheSameCommandRejoinsARunningRunFromTheStart(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)

	first := o.abandon(t, rejoinable)
	exit, stdout, stderr := o.ibxRun(t, rejoinable)

	if exit != 3 || pidLine(stdout) != first || stdout != first+"1\n2\n3\n4\n5\n6\n" || !strings.HasPrefix(stderr, "err1\nerr2\nerr3\nerr4\nerr5\nerr6\nibx: Rejoined") {
		t.Errorf("exited %d with stdout %q and stderr %q, want 3 and the whole output of the Run that printed %q", exit, stdout, stderr, first)
	}
	entries := readLog(t, o.sender, o.ibx)
	last := entries[len(entries)-1]
	if !last.Rejoined || !strings.Contains(last.Reason, "Rejoin") || pidLine(stdout) != first {
		t.Errorf("the last log entry %+v doesn't say it Rejoined a Run", last)
	}

	_, again, _ := o.ibxRun(t, rejoinable)
	if pidLine(again) == first {
		t.Errorf("a command sent after its Run was delivered Rejoined it instead of starting a fresh Run")
	}
}

func TestAChangedFileStartsAFreshRun(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)

	first := o.abandon(t, rejoinable)
	write(t, o.checkout, "a.txt", "changed\n")
	exit, stdout, _ := o.ibxRun(t, rejoinable)

	if exit != 3 || pidLine(stdout) == first {
		t.Errorf("exited %d with stdout %q, want 3 from a fresh Run, not the one that printed %q", exit, stdout, first)
	}
}

func TestARunThatFinishedUnattendedReturnsItsResultOnRejoin(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	command := "echo pid=$$; sleep 2; echo from-the-run > a.txt; echo late >&2; exit 5"

	first := o.abandon(t, command)
	o.waitFor(t, "the Run to finish", 30*time.Second, func() bool { return o.processes(t, "sleep 2") == "" })
	time.Sleep(time.Second)
	exit, stdout, stderr := o.ibxRun(t, command)

	if exit != 5 || stdout != first || !strings.HasPrefix(stderr, "late\n") {
		t.Errorf("exited %d with stdout %q and stderr %q, want 5 and the output of the Run that printed %q", exit, stdout, stderr, first)
	}
	if got, _ := content(t, o.checkout, "a.txt"); got != "from-the-run\n" {
		t.Errorf("a.txt holds %q after Rejoin, want the Run's version", got)
	}
}
