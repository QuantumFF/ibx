package helper

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func ask[T any](t *testing.T, req Request) (T, string) {
	t.Helper()
	request, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Serve(bytes.NewReader(append(request, '\n')), &out); err != nil {
		t.Fatal(err)
	}
	var answer T
	kind, payload, err := readFrame(&out)
	if err != nil {
		t.Fatal(err)
	}
	if kind == frameError {
		return answer, string(payload)
	}
	if err := json.Unmarshal(payload, &answer); err != nil {
		t.Fatal(err)
	}
	return answer, ""
}

func reserve(t *testing.T, state, run string, seen int) Reservation {
	t.Helper()
	r, failure := ask[Reservation](t, Request{Op: OpReserve, State: state, Run: run, Seen: seen})
	if failure != "" {
		t.Fatalf("reserving %s failed: %s", run, failure)
	}
	return r
}

func going(t *testing.T, state string) int {
	t.Helper()
	r, failure := ask[Report](t, Request{Op: OpReport, State: state})
	if failure != "" {
		t.Fatal(failure)
	}
	return r.Going()
}

func TestAReservationCountsAsARunAtOnce(t *testing.T) {
	state := t.TempDir()

	r := reserve(t, state, "aa", 0)
	if r.Refused != "" || r.Report.Going() != 1 {
		t.Errorf("reserving answered %+v, want it accepted with 1 Run going", r)
	}
	if n := going(t, state); n != 1 {
		t.Errorf("the report counts %d Runs after a reservation, want 1", n)
	}
	reserve(t, state, "bb", 1)
	if n := going(t, state); n != 2 {
		t.Errorf("the report counts %d Runs after two reservations, want 2", n)
	}
}

func TestReservingAgainKeepsOneReservation(t *testing.T) {
	state := t.TempDir()
	reserve(t, state, "aa", 0)

	if r := reserve(t, state, "aa", 0); r.Refused != "" {
		t.Errorf("renewing the reservation was refused: %s", r.Refused)
	}
	if n := going(t, state); n != 1 {
		t.Errorf("the report counts %d Runs after renewing one reservation, want 1", n)
	}
}

func TestAReservationMadeOnAnOldCountIsRefused(t *testing.T) {
	state := t.TempDir()
	reserve(t, state, "aa", 0)

	r := reserve(t, state, "bb", 0)
	if !strings.Contains(r.Refused, "1 Run") || r.Report.Going() != 1 {
		t.Errorf("reserving on a count of 0 answered %+v, want a refusal naming 1 Run and the report counting it", r)
	}
	if n := going(t, state); n != 1 {
		t.Errorf("the report counts %d Runs after a refusal, want 1", n)
	}
}

func TestAPausedOrFullMachineRefusesAReservation(t *testing.T) {
	state := t.TempDir()
	askSettings(t, state, SettingChange{Name: "run_limit", Value: "1"})
	reserve(t, state, "aa", 0)
	if r := reserve(t, state, "bb", 1); !strings.Contains(r.Refused, "limit") {
		t.Errorf("reserving past the Run limit answered %+v, want a refusal naming the limit", r)
	}

	paused := t.TempDir()
	askSettings(t, paused, SettingChange{Name: "paused", Value: "true"})
	if r := reserve(t, paused, "aa", 0); !strings.Contains(r.Refused, "Paused") || !r.Report.Settings.Paused {
		t.Errorf("reserving on a Paused Machine answered %+v, want a refusal saying it is Paused", r)
	}
}

func TestAReservationLapsesWhenItsRunNeverStarts(t *testing.T) {
	state := t.TempDir()
	defer func(lasts time.Duration) { reservationLasts = lasts }(reservationLasts)
	reservationLasts = 50 * time.Millisecond
	reserve(t, state, "aa", 0)

	time.Sleep(100 * time.Millisecond)
	if n := going(t, state); n != 0 {
		t.Errorf("the report counts %d Runs after the reservation lapsed, want 0", n)
	}
}

func TestReleasingAReservationFreesItsRoom(t *testing.T) {
	state := t.TempDir()
	reserve(t, state, "aa", 0)

	if _, failure := ask[Reservation](t, Request{Op: OpRelease, State: state, Run: "aa"}); failure != "" {
		t.Fatal(failure)
	}
	if n := going(t, state); n != 0 {
		t.Errorf("the report counts %d Runs after the release, want 0", n)
	}
}

func TestStartingTheReservedRunTakesItsReservation(t *testing.T) {
	state := t.TempDir()
	checkout := t.TempDir()
	askSettings(t, state, SettingChange{Name: "run_limit", Value: "1"})
	reserve(t, state, "aa", 0)

	req := Request{Op: OpStart, State: state, Run: "aa", Dir: checkout, Command: "sleep 3", Mirrors: filepath.Join(state, "mirrors"), Mirror: "m", Checkout: checkout, GitDir: ".git", Mirrored: []string{checkout}}
	d, err := findRun(state, req.Run, req.Part)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := startUnlessRefused(d, req); err != nil {
		t.Fatalf("starting the reserved Run on a Machine with a limit of 1 failed: %v", err)
	}
	t.Cleanup(func() {
		if data, err := os.ReadFile(d.pid()); err == nil {
			if pid, err := strconv.Atoi(string(data)); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	if n := going(t, state); n != 1 {
		t.Errorf("the report counts %d Runs once the reserved Run started, want 1", n)
	}
}

func TestASetupScriptAndTheReservationItRunsForCountOnce(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	askSettings(t, state, SettingChange{Name: "run_limit", Value: "2"})
	reserve(t, state, "aa", 0)
	reserve(t, state, "bb", 1)

	var started []runDir
	t.Cleanup(func() {
		for _, d := range started {
			if data, err := os.ReadFile(d.pid()); err == nil {
				if pid, err := strconv.Atoi(string(data)); err == nil {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			}
		}
	})
	for _, s := range []struct{ run, parent, project string }{{"cc", "aa", "one"}, {"dd", "bb", "two"}} {
		checkout := t.TempDir()
		req := Request{Op: OpStart, State: state, Run: s.run, Dir: checkout, Command: "sleep 3", Mirrors: filepath.Join(state, "mirrors"), Mirror: s.project, Checkout: checkout, GitDir: ".git", Mirrored: []string{checkout}, Setup: &SetupMark{Key: "project-" + s.project, Digest: "d"}, SetupFor: s.parent}
		d, err := findRun(state, req.Run, req.Part)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := startUnlessRefused(d, req); err != nil {
			t.Fatalf("starting the Setup Script for %s on a Machine with a limit of 2 failed: %v", s.parent, err)
		}
		started = append(started, d)
	}
	if n := going(t, state); n != 2 {
		t.Errorf("the report counts %d Runs while two reserved Runs set up, want 2", n)
	}
}
