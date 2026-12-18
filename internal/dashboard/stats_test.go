package dashboard

import (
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

	if len(s.ByMachine) != 2 || s.ByMachine[0].Name != "desk" || s.ByMachine[0].Runs != 2 || s.ByMachine[0].Percent != 50 || s.Machine("tower").Failed != 2 {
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
	if a.PerDot() != 3 || a.Top != 30 {
		t.Errorf("each dot is %d Runs and the top %d, want 3 and 30", a.PerDot(), a.Top)
	}
	lit := 0
	for _, d := range a.Columns[23].Dots {
		if d.Tone == "ok" {
			lit++
		}
	}
	if lit != 9 || a.Columns[24].Dots[0].Tone != "bad" || a.Columns[1].Dots[0].Tone != "off" {
		t.Errorf("column 23 lights %d dots, column 24 starts with %q", lit, a.Columns[24].Dots[0].Tone)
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
	if len(got) != 3 || got[0].X != "0.00" || got[1].X != "10.00" || got[2].Width != "80.00" || got[2].Tone != "command" {
		t.Errorf("segments %+v", got)
	}
}

func TestTheFormatsReadAsText(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0:                             "0 s",
		1500 * time.Millisecond:       "1.5 s",
		42 * time.Second:              "42 s",
		3*time.Minute + 4*time.Second: "3 min 4 s",
		2*time.Hour + 5*time.Minute:   "2 h 5 min",
		72 * time.Hour:                "3 days",
	} {
		if got := span(d); got != want {
			t.Errorf("span(%v) = %q, want %q", d, got, want)
		}
	}
	if got := size(1536 << 20); got != "1.5 GiB" {
		t.Errorf("size = %q", got)
	}
	if signed(3) != "+3" || signed(-2) != "−2" || signed(0) != "±0" {
		t.Error("signed numbers read wrong")
	}
}
