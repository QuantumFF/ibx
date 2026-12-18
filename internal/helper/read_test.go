package helper

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func finishedRun(t *testing.T, state, command string) runDir {
	t.Helper()
	checkout := t.TempDir()
	req := Request{Op: OpStart, State: state, Run: "abc125", Dir: checkout, Command: command, InPlace: true}
	d, err := findRun(state, req.Run, req.Part)
	if err != nil {
		t.Fatal(err)
	}
	if err := start(d, req); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if data, err := os.ReadFile(d.pid()); err == nil {
			if pid, err := strconv.Atoi(string(data)); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	for deadline := time.Now().Add(10 * time.Second); !d.finished(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the Run didn't finish")
		}
	}
	return d
}

func readOver(t *testing.T, req Request) (Output, string, string) {
	t.Helper()
	line, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Serve(bytes.NewReader(append(line, '\n')), &out); err != nil {
		t.Fatal(err)
	}
	var s session
	var stdout, stderr strings.Builder
	if err := s.relay(bufio.NewReader(&out), func() {}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	var o Output
	if err := json.Unmarshal(s.result, &o); err != nil {
		t.Fatal(err)
	}
	return o, stdout.String(), stderr.String()
}

func TestReadingAFinishedRunGivesItsStoredOutputWithoutAttending(t *testing.T) {
	state := t.TempDir()
	d := finishedRun(t, state, "echo one; echo two >&2; echo three; exit 4")
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(d.heartbeat(), past, past); err != nil {
		t.Fatal(err)
	}

	o, stdout, stderr := readOver(t, Request{Op: OpRead, State: state, Run: "abc125"})

	if stdout != "one\nthree\n" || stderr != "two\n" {
		t.Errorf("read stdout %q and stderr %q", stdout, stderr)
	}
	if !o.Kept || !o.Run.Finished || o.Result == nil || o.Result.ExitCode != 4 || o.Run.Command != "echo one; echo two >&2; echo three; exit 4" || o.Skipped != 0 {
		t.Errorf("read %+v, want the finished Run with exit code 4 and its command", o)
	}
	if !d.lastBeat().Equal(past) {
		t.Errorf("reading moved the heartbeat to %v, so it counted as attending", d.lastBeat())
	}

	again, stdout, _ := readOver(t, Request{Op: OpRead, State: state, Run: "abc125", Offset: o.Offset})
	if stdout != "" || again.Offset != o.Offset {
		t.Errorf("reading again from offset %d gave %q and offset %d", o.Offset, stdout, again.Offset)
	}
}

func TestReadingTheTailLeavesOutTheStart(t *testing.T) {
	state := t.TempDir()
	finishedRun(t, state, "for i in 1 2 3 4 5 6 7 8 9; do echo line$i; done")

	o, stdout, _ := readOver(t, Request{Op: OpRead, State: state, Run: "abc125", Tail: 20})

	if o.Skipped == 0 || !strings.HasSuffix(stdout, "line9\n") || strings.Contains(stdout, "line1\n") || len(stdout) > 20 {
		t.Errorf("the tail of 20 bytes read %q and skipped %d bytes", stdout, o.Skipped)
	}
}

func TestReadingARunThisMachineDoesNotKeep(t *testing.T) {
	o, stdout, _ := readOver(t, Request{Op: OpRead, State: t.TempDir(), Run: "abc126"})
	if o.Kept || stdout != "" {
		t.Errorf("read %+v and %q from a Run that isn't there", o, stdout)
	}
}
