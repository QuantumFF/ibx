package helper

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func wait(t *testing.T, state, run string) Report {
	t.Helper()
	r, failure := ask[Report](t, Request{Op: OpWait, State: state, Run: run, Command: "make " + run, Checkout: "/src/" + run, From: "desk"})
	if failure != "" {
		t.Fatalf("waiting with %s failed: %s", run, failure)
	}
	return r
}

func queued(r Report) []string {
	var runs []string
	for _, w := range r.Queue {
		runs = append(runs, w.Run)
	}
	return runs
}

func TestWaitingRunsAreQueuedInArrivalOrder(t *testing.T) {
	state := t.TempDir()
	wait(t, state, "aa")
	wait(t, state, "bb")

	r := wait(t, state, "aa")
	if got := queued(r); !slices.Equal(got, []string{"aa", "bb"}) {
		t.Errorf("the Queue is %v after aa waited again, want [aa bb]", got)
	}
	if r.Ahead("aa") != 0 || r.Ahead("bb") != 1 || r.Ahead("cc") != 2 {
		t.Errorf("ahead of aa, bb and a Run not in the Queue: %d, %d, %d, want 0, 1, 2", r.Ahead("aa"), r.Ahead("bb"), r.Ahead("cc"))
	}
	w := r.Queue[1]
	if w.Command != "make bb" || w.Checkout != "/src/bb" || w.From != "desk" || time.Since(w.Since) > time.Minute {
		t.Errorf("the Queue holds %+v for bb, want its command, Checkout, Sender and when it arrived", w)
	}
}

func TestRunsWaitingAheadCountAgainstTheRunLimitOfAReservation(t *testing.T) {
	state := t.TempDir()
	askSettings(t, state, SettingChange{Name: "run_limit", Value: "1"})
	wait(t, state, "aa")

	if r := reserve(t, state, "bb", 1); !strings.Contains(r.Refused, "limit") {
		t.Errorf("a Run behind the Queue reserving answered %+v, want a refusal naming the limit", r)
	}
	r := reserve(t, state, "aa", 0)
	if r.Refused != "" {
		t.Fatalf("the first Run in the Queue was refused: %s", r.Refused)
	}
	if got := queued(r.Report); len(got) != 0 {
		t.Errorf("the Queue is %v after its only Run reserved room, want it empty", got)
	}
}

func TestALeavingRunLeavesTheQueue(t *testing.T) {
	state := t.TempDir()
	wait(t, state, "aa")
	wait(t, state, "bb")

	if _, failure := ask[Report](t, Request{Op: OpLeave, State: state, Run: "aa"}); failure != "" {
		t.Fatal(failure)
	}
	if got := queued(wait(t, state, "bb")); !slices.Equal(got, []string{"bb"}) {
		t.Errorf("the Queue is %v after aa left, want [bb]", got)
	}
}

func TestAWaitingRunLapsesWhenItsSenderStopsAsking(t *testing.T) {
	state := t.TempDir()
	defer func(lasts time.Duration) { waitingLasts = lasts }(waitingLasts)
	waitingLasts = 50 * time.Millisecond
	wait(t, state, "aa")

	time.Sleep(100 * time.Millisecond)
	if got := queued(wait(t, state, "bb")); !slices.Equal(got, []string{"bb"}) {
		t.Errorf("the Queue is %v after aa lapsed, want [bb]", got)
	}
}

func TestMovingARunChangesItsPlaceInTheQueue(t *testing.T) {
	state := t.TempDir()
	for _, run := range []string{"aa", "bb", "cc"} {
		wait(t, state, run)
	}

	r, failure := ask[Report](t, Request{Op: OpMove, State: state, Run: "cc", Position: 1})
	if failure != "" {
		t.Fatal(failure)
	}
	if got := queued(r); !slices.Equal(got, []string{"cc", "aa", "bb"}) {
		t.Errorf("the Queue is %v after moving cc first, want [cc aa bb]", got)
	}
	wait(t, state, "dd")
	r, _ = ask[Report](t, Request{Op: OpMove, State: state, Run: "cc", Position: 9})
	if got := queued(r); !slices.Equal(got, []string{"aa", "bb", "dd", "cc"}) {
		t.Errorf("the Queue is %v after moving cc past the end, want [aa bb dd cc]", got)
	}
	if got := queued(wait(t, state, "cc")); !slices.Equal(got, []string{"aa", "bb", "dd", "cc"}) {
		t.Errorf("the Queue is %v after cc waited again, want it to keep its place: [aa bb dd cc]", got)
	}
	if r, failure := ask[Report](t, Request{Op: OpMove, State: state, Run: "ee", Position: 1}); failure != "" || slices.Contains(queued(r), "ee") {
		t.Errorf("moving a Run that isn't waiting answered the Queue %v and failure %q, want the Queue without it", queued(r), failure)
	}
}

func TestAShortRunReservesPastTheRunsWaitingInTheQueue(t *testing.T) {
	state := t.TempDir()
	askSettings(t, state, SettingChange{Name: "run_limit", Value: "1"})
	wait(t, state, "aa")
	wait(t, state, "bb")

	r, failure := ask[Reservation](t, Request{Op: OpReserve, State: state, Run: "cc", Seen: 0, Short: true})
	if failure != "" || r.Refused != "" {
		t.Fatalf("a short Run reserving past the Queue answered %+v, %q, want room", r, failure)
	}
	if got := queued(r.Report); !slices.Equal(got, []string{"aa", "bb"}) {
		t.Errorf("the Queue is %v after a short Run reserved room, want [aa bb] still waiting", got)
	}
	if r, _ := ask[Reservation](t, Request{Op: OpReserve, State: state, Run: "dd", Seen: 1, Short: true}); !strings.Contains(r.Refused, "limit") {
		t.Errorf("a second short Run reserving at the Run limit answered %+v, want a refusal naming the limit", r)
	}
}
