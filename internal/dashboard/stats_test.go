package dashboard

import (
	"slices"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/runlog"
)

func code(n int) *int {
	return &n
}

func entry(start time.Time, took time.Duration, machine, command string, exit int) runlog.Entry {
	return runlog.Entry{Kind: runlog.KindRun, Run: command + start.Format("1504"), Start: start, End: start.Add(took), Command: command, Machine: machine, Project: "app-1", ExitCode: code(exit)}
}

func TestGatherCountsTheRunsOfThePeriod(t *testing.T) {
	now := time.Date(2026, 12, 18, 15, 30, 0, 0, time.Local)
	timed := entry(now.Add(-2*time.Hour), 10*time.Second, "desk", "go test", 0)
	timed.Timing = &runlog.Timing{Connect: 500, Push: 1000, Queue: 1500, Command: 7000, Return: 500}
	broken := entry(now.Add(-time.Hour), 2*time.Second, "tower", "go test", 125)
	broken.Error = "the connection broke"
	entries := []runlog.Entry{
		entry(now.Add(-30*time.Hour), time.Second, "desk", "make", 0),
		entry(now.Add(-3*time.Hour), 4*time.Second, "tower", "make", 1),
		timed,
		{Kind: runlog.KindLocal, Start: now.Add(-90 * time.Minute), End: now.Add(-90 * time.Minute), Command: "adb devices"},
		broken,
		entry(now.Add(-10*time.Minute), 6*time.Second, "desk", "go test", 0),
	}

	s := gather(entries, periodNamed("24h"), now)

	got := s.Totals
	if got.Runs != 4 || got.Before != 1 || got.Failed != 1 || got.Broke != 1 || got.KeptHere != 1 {
		t.Errorf("totals are %+v, want 4 Runs, 1 before, 1 failed, 1 broken and 1 kept here", got)
	}
	if got.SuccessRate() != 50 || got.Change() != 3 {
		t.Errorf("success rate %d%% and change %d, want 50%% and 3", got.SuccessRate(), got.Change())
	}
	if got.Median != 5*time.Second || got.Slowest != 10*time.Second {
		t.Errorf("median %v and slowest %v, want 5s and 10s", got.Median, got.Slowest)
	}
	if got.Overhead != 2*time.Second || got.OverheadShare() != 20 || got.OverheadEach() != 2*time.Second {
		t.Errorf("overhead %v, %d%% of the timed Runs' time, %v a Run; want 2s, 20%% and 2s", got.Overhead, got.OverheadShare(), got.OverheadEach())
	}
	if got.Waited != time.Second {
		t.Errorf("waited %v in the Queue, want 1s without the first connection", got.Waited)
	}

	if len(s.ByMachine) != 2 || s.ByMachine[0].Name != "desk" || s.ByMachine[0].Runs != 2 || s.ByMachine[0].Percent != 50 || s.ByMachine[1].Name != "tower" || s.ByMachine[1].Failed != 2 {
		t.Errorf("by Machine %+v", s.ByMachine)
	}
	if len(s.Commands) != 2 || s.Commands[0].Name != "go test" || s.Commands[0].Runs != 3 || !s.Commands[0].Last.Equal(now.Add(-10*time.Minute)) {
		t.Errorf("commands %+v", s.Commands)
	}
	if len(s.ByAgent) != 1 || s.ByAgent[0].Name != "A person" {
		t.Errorf("by agent %+v", s.ByAgent)
	}
	if len(s.Failures) != 2 || s.Failures[0].Outcome != broke || s.Failures[1].Outcome != failed {
		t.Errorf("failures %+v", s.Failures)
	}
	if len(s.Recent) != 5 || s.Recent[0].Command != "go test" || s.Recent[4].Command != "make" {
		t.Errorf("recent Runs %+v", s.Recent)
	}
	if len(s.Phases) != len(phaseKinds) || s.Phases[4].Name != "The command" || s.Phases[4].Percent != 70 {
		t.Errorf("phases %+v", s.Phases)
	}
}

func TestTheChartPutsEachRunInItsHour(t *testing.T) {
	now := time.Date(2026, 12, 18, 15, 30, 0, 0, time.Local)
	var runs []runlog.Entry
	for range 25 {
		runs = append(runs, entry(time.Date(2026, 12, 18, 14, 10, 0, 0, time.Local), time.Second, "desk", "make", 0))
	}
	runs = append(runs, entry(time.Date(2026, 12, 18, 15, 5, 0, 0, time.Local), time.Second, "desk", "make", 2))
	runs = append(runs, entry(time.Date(2026, 12, 17, 15, 45, 0, 0, time.Local), time.Second, "desk", "make", 0))
	runs = append(runs, entry(time.Date(2026, 12, 17, 15, 15, 0, 0, time.Local), time.Second, "desk", "make", 0))

	a := gather(runs, periodNamed("24h"), now).Activity

	if len(a.Columns) != 25 || !a.Columns[24].Start.Equal(time.Date(2026, 12, 18, 15, 0, 0, 0, time.Local)) || !a.Columns[0].Start.Equal(time.Date(2026, 12, 17, 15, 30, 0, 0, time.Local)) {
		t.Fatalf("the chart has %d columns, from %v to %v", len(a.Columns), a.Columns[0].Start, a.Columns[len(a.Columns)-1].Start)
	}
	if a.Columns[23].Succeeded != 25 || a.Columns[24].Failed != 1 || a.Busiest != 25 || a.Columns[0].Succeeded != 1 {
		t.Errorf("columns 0, 23 and 24 are %+v, %+v and %+v", a.Columns[0], a.Columns[23], a.Columns[24])
	}
}

func TestTheDailyChartFollowsTheCalendar(t *testing.T) {
	now := time.Date(2026, 12, 18, 15, 30, 0, 0, time.Local)
	starts := bucketStarts(periodNamed("30d"), now)
	if len(starts) != 31 || !starts[30].Equal(time.Date(2026, 12, 18, 0, 0, 0, 0, time.Local)) || !starts[0].Equal(time.Date(2026, 11, 18, 0, 0, 0, 0, time.Local)) {
		t.Errorf("the days run from %v to %v", starts[0], starts[len(starts)-1])
	}
}

func TestTheChartCoversThePeriodAcrossAClockChange(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	now := time.Date(2026, 3, 9, 0, 15, 0, 0, newYork)
	for _, name := range []string{"24h", "7d", "30d"} {
		p := periodNamed(name)
		starts := bucketStarts(p, now)
		if starts[0].After(now.Add(-p.length)) || starts[len(starts)-1].After(now) {
			t.Errorf("the %s chart runs from %v to %v, which leaves out part of the period from %v", name, starts[0], starts[len(starts)-1], now.Add(-p.length))
		}
	}
}

func TestARunsTimingBecomesSegments(t *testing.T) {
	e := entry(time.Now(), 10*time.Second, "desk", "make", 0)
	e.Timing = &runlog.Timing{Connect: 1000, Push: 1000, Command: 8000}
	got := logged(e).Segments
	if len(got) != 3 || got[0].at != 0 || got[1].at != 10 || got[2].width != 80 || got[2].Tone != "command" {
		t.Errorf("segments %+v", got)
	}
}

func TestTheChartSplitsAMachinesTimeOverTheHoursItWasBusy(t *testing.T) {
	now := time.Date(2026, 12, 18, 15, 30, 0, 0, time.Local)
	runs := []runlog.Entry{
		entry(time.Date(2026, 12, 18, 13, 40, 0, 0, time.Local), 90*time.Minute, "desk", "make", 0),
		entry(time.Date(2026, 12, 18, 14, 0, 0, 0, time.Local), 10*time.Minute, "tower", "make", 0),
	}

	columns := gather(runs, periodNamed("24h"), now).Activity.Columns

	if got := []time.Duration{columns[22].Busy["desk"], columns[23].Busy["desk"], columns[24].Busy["desk"], columns[23].Busy["tower"]}; !slices.Equal(got, []time.Duration{20 * time.Minute, time.Hour, 10 * time.Minute, 10 * time.Minute}) {
		t.Errorf("desk was busy %v, %v and %v from 13:00, and tower %v at 14:00; want 20m, 1h, 10m and 10m", got[0], got[1], got[2], got[3])
	}
}

func TestGatherSortsRunsByLengthAndNamesWhatStayedHere(t *testing.T) {
	now := time.Date(2026, 12, 18, 15, 30, 0, 0, time.Local)
	kept := runlog.Entry{Kind: runlog.KindLocal, Start: now.Add(-time.Hour), End: now.Add(-time.Hour), Command: "adb devices", Reason: "adb needs the phone on this computer"}
	runs := []runlog.Entry{kept, kept}
	for i := range 20 {
		runs = append(runs, entry(now.Add(-time.Hour), time.Duration(i+1)*time.Second, "desk", "cd app && go test ./... -run "+string(rune('A'+i)), 0))
	}
	runs = append(runs, entry(now.Add(-time.Hour), 20*time.Minute, "desk", "go test -race ./...", 1))

	s := gather(runs, periodNamed("24h"), now)

	if first, second, last := s.Durations[0], s.Durations[1], s.Durations[len(s.Durations)-1]; first.Succeeded != 9 || second.Succeeded != 11 || last.Failed != 1 {
		t.Errorf("the lengths are %+v, want 9 below 10 s, 11 below 30 s and 1 failed above 15 min", s.Durations)
	}
	if s.Totals.P95 != 20*time.Second || s.Totals.Spent != 210*time.Second+20*time.Minute {
		t.Errorf("95%% of the Runs took %v or less and all of them %v, want 20s and 23m30s", s.Totals.P95, s.Totals.Spent)
	}
	if len(s.Commands) != 1 || s.Commands[0].Name != "go test" || s.Commands[0].Runs != 21 {
		t.Errorf("the commands are %+v, want go test with every Run", s.Commands)
	}
	if len(s.Kept) != 1 || s.Kept[0].Name != kept.Reason || s.Kept[0].Runs != 2 {
		t.Errorf("the reasons to stay here are %+v, want %q twice", s.Kept, kept.Reason)
	}
	if hour := s.Activity.Columns[23]; hour.KeptHere != 2 || hour.Median != 11*time.Second || hour.P95 != 20*time.Second {
		t.Errorf("the hour is %+v, want 2 kept here, a median of 11s and 20s at 95%%", hour)
	}
}
