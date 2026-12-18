package main_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

const machineHelpers = machineState + "/helpers"

func helperName(t *testing.T, ibx string) string {
	t.Helper()
	f, err := os.Open(ibx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		t.Fatal(err)
	}
	return "ibx-" + hex.EncodeToString(sum.Sum(nil))[:16]
}

func (o *oneMachine) helpers(t *testing.T) []string {
	t.Helper()
	return strings.Fields(o.machine.Exec(t, "ls -1 "+machineHelpers+" 2>/dev/null || true"))
}

func (o *oneMachine) runFrom(t *testing.T, ibx, command string) (int, string, string) {
	t.Helper()
	cmd := o.sender.Command(ibx, "run", command)
	cmd.Dir = o.checkout
	return run(t, cmd)
}

func TestAMachineWithoutTheHelperGetsItBackOnTheNextRun(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	o.machine.Exec(t, "rm -rf "+machineHelpers)
	name := helperName(t, o.ibx)

	if exit, stdout, stderr := o.ibxRun(t, "echo hello"); exit != 0 || stdout != "hello\n" {
		t.Fatalf("exited %d with stdout %q and stderr %q", exit, stdout, stderr)
	}

	if got := o.helpers(t); !slices.Equal(got, []string{name}) {
		t.Fatalf("the Machine has the helpers %q, want only %s", got, name)
	}
	if got := o.machine.Exec(t, machineHelpers+"/"+name+" version"); got != "ibx dev\n" {
		t.Errorf("the helper on the Machine says %q to `version`, want \"ibx dev\\n\"", got)
	}
}

func TestARunUnderAnOlderHelperFinishesAndCanBeRejoinedAfterAnUpdate(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	older := harness.BuildOtherIBX(t)
	done := make(chan struct{})
	var exit int
	var stdout, stderr string
	go func() {
		defer close(done)
		exit, stdout, stderr = o.runFrom(t, older, "for i in $(seq 1 8); do echo $i; sleep 1; done; exit 7")
	}()
	o.waitFor(t, "the Run to start", 30*time.Second, func() bool { return o.processes(t, "seq 1 8") != "" })

	if exit, out, errOut := o.ibxRun(t, "echo newer"); exit != 0 || out != "newer\n" {
		t.Fatalf("the Run with the newer helper exited %d with stdout %q and stderr %q", exit, out, errOut)
	}
	if got, want := o.helpers(t), []string{helperName(t, older), helperName(t, o.ibx)}; !sameNames(got, want) {
		t.Fatalf("after the update the Machine has the helpers %q, want %q", got, want)
	}

	id := o.runningRun(t)
	olderSessions := func() int { return strings.Count(o.processes(t, helperName(t, older)+" helper$"), "\n") }
	if n := olderSessions(); n != 1 {
		t.Fatalf("the older helper serves %d sessions before the attach, want the older Sender's alone", n)
	}
	attached := make(chan string)
	go func() { attached <- o.attach(t, helperName(t, o.ibx), id) }()
	o.waitFor(t, "the older helper to serve the attach too", 30*time.Second, func() bool { return olderSessions() == 2 })
	rejoined := <-attached
	<-done

	var want strings.Builder
	for i := 1; i <= 8; i++ {
		fmt.Fprintf(&want, "%d\n", i)
	}
	if exit != 7 || stdout != want.String() {
		t.Errorf("the Run under the older helper exited %d with stdout %q and stderr %q, want 7 and 1 to 8", exit, stdout, stderr)
	}
	if !containsInOrder(rejoined, "1\n", "8\n", `"exit_code":7`) {
		t.Errorf("attaching through the newer helper got %q, want the output 1 to 8 and exit code 7", rejoined)
	}
}

func TestHelpersNoRunUsesAreDeleted(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	o.setUnattendedLimit(t, "2s")
	older := harness.BuildOtherIBX(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _, _ = o.runFrom(t, older, "sleep 6")
	}()
	o.waitFor(t, "the Run to start", 30*time.Second, func() bool { return o.processes(t, "sleep 6") != "" })
	o.machine.Exec(t, "cd "+machineHelpers+" && touch ibx-0123456789abcdef.partial-0011 && touch -t 200001010000 *")

	if exit, out, errOut := o.ibxRun(t, "true"); exit != 0 {
		t.Fatalf("exited %d with stdout %q and stderr %q", exit, out, errOut)
	}
	if got, want := o.helpers(t), []string{helperName(t, older), helperName(t, o.ibx)}; !sameNames(got, want) {
		t.Fatalf("while a Run uses the older helper the Machine has the helpers %q, want %q", got, want)
	}

	<-done
	o.waitFor(t, "the finished Run's folder to go", 30*time.Second, func() bool {
		return strings.TrimSpace(o.machine.Exec(t, "ls "+machineState+"/runs | wc -l")) == "0"
	})
	o.machine.Exec(t, "touch -t 200001010000 "+machineHelpers+"/*")
	if exit, out, errOut := o.ibxRun(t, "true"); exit != 0 {
		t.Fatalf("exited %d with stdout %q and stderr %q", exit, out, errOut)
	}
	if got, want := o.helpers(t), []string{helperName(t, o.ibx)}; !sameNames(got, want) {
		t.Errorf("once no Run uses the older helper the Machine has the helpers %q, want %q", got, want)
	}
}

func TestAnInterruptedUploadLeavesNoHelper(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	o.machine.Exec(t, "rm -rf "+machineHelpers)
	o.sender.LimitSSHInput(t, 1<<20)

	if exit, out, errOut := o.ibxRun(t, "echo hello"); exit != ibxFailure {
		t.Fatalf("with the upload cut short ibx exited %d with stdout %q and stderr %q, want %d", exit, out, errOut, ibxFailure)
	}
	if got := o.helpers(t); len(got) != 0 {
		t.Fatalf("after an interrupted upload the Machine has the helpers %q, want none", got)
	}

	o.sender.LimitSSHInput(t, 0)
	if exit, out, errOut := o.ibxRun(t, "echo hello"); exit != 0 || out != "hello\n" {
		t.Errorf("after the connection recovered ibx exited %d with stdout %q and stderr %q", exit, out, errOut)
	}
}

func (o *oneMachine) runningRun(t *testing.T) string {
	t.Helper()
	exit, out, errOut := run(t, o.sender.Command(o.ibx, "runs"))
	var running []string
	for line := range strings.Lines(out) {
		if fields := strings.Split(line, "\t"); len(fields) == 4 && fields[2] == "running" {
			running = append(running, fields[1])
		}
	}
	if exit != 0 || len(running) != 1 {
		t.Fatalf("ibx runs exited %d with stdout %q and stderr %q, want one running Run", exit, out, errOut)
	}
	return running[0]
}

func (o *oneMachine) attach(t *testing.T, helper, id string) string {
	t.Helper()
	request := fmt.Sprintf(`{"op":"attach","state":".local/state/ibx-dev","run":%q,"part":0}`, id)
	return o.machine.Exec(t, "cd && { printf '%s\\n' "+shellQuote(request)+"; while printf '\\n'; do sleep 1; done; } 2>/dev/null | timeout 60 "+machineHelpers+"/"+helper+" helper")
}

func sameNames(got, want []string) bool {
	got, want = slices.Clone(got), slices.Clone(want)
	slices.Sort(got)
	slices.Sort(want)
	return slices.Equal(got, want)
}

func containsInOrder(s string, parts ...string) bool {
	for _, p := range parts {
		i := strings.Index(s, p)
		if i < 0 {
			return false
		}
		s = s[i+len(p):]
	}
	return true
}
