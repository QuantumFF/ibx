package dashboard

import (
	"cmp"
	"slices"
	"time"

	"github.com/QuantumFF/ibx/internal/commandline"
	"github.com/QuantumFF/ibx/internal/runlog"
)

type period struct {
	Name   string
	Label  string
	Every  string
	length time.Duration
	bucket time.Duration
	days   bool
}

var periods = []period{
	{Name: "24h", Label: "24 hours", Every: "hour", length: 24 * time.Hour, bucket: time.Hour},
	{Name: "7d", Label: "7 days", Every: "4 hours", length: 7 * 24 * time.Hour, bucket: 4 * time.Hour},
	{Name: "30d", Label: "30 days", Every: "day", length: 30 * 24 * time.Hour, bucket: 24 * time.Hour, days: true},
}

func periodNamed(name string) period {
	for _, p := range periods {
		if p.Name == name {
			return p
		}
	}
	return periods[0]
}

type outcome string

const (
	succeeded outcome = "ok"
	failed    outcome = "failed"
	broke     outcome = "broke"
)

func outcomeOf(e runlog.Entry) outcome {
	switch {
	case e.Error != "":
		return broke
	case e.ExitCode != nil && *e.ExitCode == 0:
		return succeeded
	}
	return failed
}

type totals struct {
	Runs     int
	Before   int
	Failed   int
	Broke    int
	Lost     int
	KeptHere int
	Median   time.Duration
	P95      time.Duration
	Slowest  time.Duration
	Spent    time.Duration
	Overhead time.Duration
	Waited   time.Duration
	Timed    int
	TimedFor time.Duration
}

func (t totals) Succeeded() int {
	return t.Runs - t.Failed - t.Broke
}

func (t totals) SuccessRate() int {
	return percent(t.Succeeded(), t.Runs)
}

func (t totals) Change() int {
	return t.Runs - t.Before
}

func (t totals) OverheadShare() int {
	return percent(int(t.Overhead), int(t.TimedFor))
}

func (t totals) OverheadEach() time.Duration {
	if t.Timed == 0 {
		return 0
	}
	return t.Overhead / time.Duration(t.Timed)
}

func percent(part, whole int) int {
	if whole <= 0 {
		return 0
	}
	return (part*100 + whole/2) / whole
}

type share struct {
	Name    string
	Runs    int
	Failed  int
	Percent int
	Median  time.Duration
	Spent   time.Duration
	Last    time.Time
}

func (s share) FailedPercent() int {
	return percent(s.Failed, s.Runs)
}

type phase struct {
	Name    string
	Tone    string
	Took    time.Duration
	Percent int
}

type segment struct {
	Name  string
	Tone  string
	Took  time.Duration
	at    float64
	width float64
}

type loggedRun struct {
	runlog.Entry
	Outcome  outcome
	Segments []segment
}

type column struct {
	Start     time.Time
	Succeeded int
	Failed    int
	KeptHere  int
	Median    time.Duration
	P95       time.Duration
	Busy      map[string]time.Duration
}

func (c column) Runs() int {
	return c.Succeeded + c.Failed
}

type band struct {
	Label     string
	Succeeded int
	Failed    int
	below     time.Duration
}

var durationBands = []band{
	{Label: "< 10 s", below: 10 * time.Second},
	{Label: "10–30 s", below: 30 * time.Second},
	{Label: "30–60 s", below: time.Minute},
	{Label: "1–2 min", below: 2 * time.Minute},
	{Label: "2–5 min", below: 5 * time.Minute},
	{Label: "5–15 min", below: 15 * time.Minute},
	{Label: "15 min +"},
}

type activity struct {
	Columns []column
	Busiest int
	Every   string
	Since   time.Time
}

const (
	topShares    = 6
	topCommands  = 8
	topReasons   = 6
	slowShare    = 95
	recentShown  = 8
	failureShown = 5
)

type phaseOf struct {
	name string
	tone string
	took func(runlog.Timing) runlog.Millis
}

var phaseKinds = []phaseOf{
	{"Connecting", "connect", func(t runlog.Timing) runlog.Millis { return t.Connect }},
	{"Sending files", "push", func(t runlog.Timing) runlog.Millis { return t.Push }},
	{"Setup Scripts", "setup", func(t runlog.Timing) runlog.Millis { return t.Setup }},
	{"Waiting in the Queue", "queue", queued},
	{"The command", "command", func(t runlog.Timing) runlog.Millis { return t.Command }},
	{"Bringing files back", "return", func(t runlog.Timing) runlog.Millis { return t.Return }},
}

func queued(t runlog.Timing) runlog.Millis {
	return max(0, t.Queue-t.Connect)
}

func millis(m runlog.Millis) time.Duration {
	return time.Duration(float64(m) * float64(time.Millisecond))
}

type stats struct {
	Totals    totals
	Activity  activity
	ByMachine []share
	ByProject []share
	ByAgent   []share
	Commands  []share
	Kept      []share
	Durations []band
	Phases    []phase
	Recent    []loggedRun
	Failures  []loggedRun
}

func gather(entries []runlog.Entry, p period, now time.Time) stats {
	since, before := now.Add(-p.length), now.Add(-2*p.length)
	var runs, kept []runlog.Entry
	var s stats
	for _, e := range entries {
		switch {
		case e.Start.Before(before) || e.Start.After(now):
		case e.Kind == runlog.KindLocal && !e.Start.Before(since):
			s.Totals.KeptHere++
			kept = append(kept, e)
		case e.Kind != runlog.KindRun:
		case e.Start.Before(since):
			s.Totals.Before++
		default:
			runs = append(runs, e)
		}
	}
	s.Totals = summarize(runs, s.Totals)
	s.Activity = chart(runs, kept, p, now)
	s.ByMachine = shares(runs, func(e runlog.Entry) string { return e.Machine }, 0)
	s.ByProject = shares(runs, func(e runlog.Entry) string { return e.Project }, topShares)
	s.ByAgent = shares(runs, func(e runlog.Entry) string { return cmp.Or(e.Agent, "A person") }, topShares)
	s.Commands = shares(runs, func(e runlog.Entry) string { return commandline.Kind(e.Command) }, topCommands)
	s.Kept = shares(kept, func(e runlog.Entry) string { return e.Reason }, topReasons)
	s.Durations = durations(runs)
	s.Phases = phases(runs)
	s.Recent = recent(entries, recentShown, func(runlog.Entry) bool { return true })
	s.Failures = recent(runs, failureShown, func(e runlog.Entry) bool { return outcomeOf(e) != succeeded })
	return s
}

func summarize(runs []runlog.Entry, t totals) totals {
	t.Runs = len(runs)
	took := make([]time.Duration, 0, len(runs))
	for _, e := range runs {
		switch outcomeOf(e) {
		case failed:
			t.Failed++
		case broke:
			t.Broke++
		}
		if e.Lost {
			t.Lost++
		}
		d := e.Duration()
		took = append(took, d)
		t.Spent += d
		if e.Timing != nil {
			t.Timed++
			t.TimedFor += d
			t.Overhead += millis(e.Timing.Connect) + millis(e.Timing.Push) + millis(e.Timing.Return)
			t.Waited += millis(queued(*e.Timing))
		}
	}
	t.Median, t.P95, t.Slowest = median(took), slow(took), slices.Max(append(took, 0))
	return t
}

func median(took []time.Duration) time.Duration {
	if len(took) == 0 {
		return 0
	}
	sorted := slices.Clone(took)
	slices.Sort(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 == 0 {
		return (sorted[middle-1] + sorted[middle]) / 2
	}
	return sorted[middle]
}

func slow(took []time.Duration) time.Duration {
	if len(took) == 0 {
		return 0
	}
	sorted := slices.Clone(took)
	slices.Sort(sorted)
	return sorted[(len(sorted)*slowShare+99)/100-1]
}

func durations(runs []runlog.Entry) []band {
	bands := slices.Clone(durationBands)
	for _, e := range runs {
		i := slices.IndexFunc(bands, func(b band) bool { return b.below == 0 || e.Duration() < b.below })
		if outcomeOf(e) == succeeded {
			bands[i].Succeeded++
		} else {
			bands[i].Failed++
		}
	}
	return bands
}

func shares(runs []runlog.Entry, key func(runlog.Entry) string, limit int) []share {
	byName := map[string]*share{}
	took := map[string][]time.Duration{}
	for _, e := range runs {
		name := key(e)
		if name == "" {
			continue
		}
		s := byName[name]
		if s == nil {
			s = &share{Name: name}
			byName[name] = s
		}
		s.Runs++
		if outcomeOf(e) != succeeded {
			s.Failed++
		}
		if e.Start.After(s.Last) {
			s.Last = e.Start
		}
		s.Spent += e.Duration()
		took[name] = append(took[name], e.Duration())
	}
	all := make([]share, 0, len(byName))
	for name, s := range byName {
		s.Percent = percent(s.Runs, len(runs))
		s.Median = median(took[name])
		all = append(all, *s)
	}
	slices.SortFunc(all, func(a, b share) int {
		return cmp.Or(cmp.Compare(b.Runs, a.Runs), cmp.Compare(a.Name, b.Name))
	})
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	return all
}

func phases(runs []runlog.Entry) []phase {
	sums := make([]time.Duration, len(phaseKinds))
	var whole time.Duration
	for _, e := range runs {
		if e.Timing == nil {
			continue
		}
		for i, k := range phaseKinds {
			d := millis(k.took(*e.Timing))
			sums[i] += d
			whole += d
		}
	}
	if whole == 0 {
		return nil
	}
	all := make([]phase, len(phaseKinds))
	for i, k := range phaseKinds {
		all[i] = phase{Name: k.name, Tone: k.tone, Took: sums[i], Percent: percent(int(sums[i]), int(whole))}
	}
	return all
}

func recent(entries []runlog.Entry, limit int, keep func(runlog.Entry) bool) []loggedRun {
	var shown []loggedRun
	for i := len(entries) - 1; i >= 0 && len(shown) < limit; i-- {
		if e := entries[i]; e.Kind == runlog.KindRun && keep(e) {
			shown = append(shown, logged(e))
		}
	}
	return shown
}

func logged(e runlog.Entry) loggedRun {
	r := loggedRun{Entry: e, Outcome: outcomeOf(e)}
	if e.Timing == nil {
		return r
	}
	var whole time.Duration
	for _, k := range phaseKinds {
		whole += millis(k.took(*e.Timing))
	}
	if whole <= 0 {
		return r
	}
	at := 0.0
	for _, k := range phaseKinds {
		d := millis(k.took(*e.Timing))
		if d <= 0 {
			continue
		}
		width := float64(d) / float64(whole) * 100
		r.Segments = append(r.Segments, segment{Name: k.name, Tone: k.tone, Took: d, at: at, width: width})
		at += width
	}
	return r
}

func chart(runs, kept []runlog.Entry, p period, now time.Time) activity {
	starts := bucketStarts(p, now)
	a := activity{Columns: make([]column, len(starts)), Every: p.Every, Since: now.Add(-p.length)}
	for i, start := range starts {
		a.Columns[i].Start, a.Columns[i].Busy = start, map[string]time.Duration{}
	}
	a.Columns[0].Start = a.Since
	took := make([][]time.Duration, len(starts))
	for _, e := range runs {
		i := bucketAt(starts, e.Start)
		if outcomeOf(e) == succeeded {
			a.Columns[i].Succeeded++
		} else {
			a.Columns[i].Failed++
		}
		took[i] = append(took[i], e.Duration())
		a.busy(e, now)
	}
	for _, e := range kept {
		a.Columns[bucketAt(starts, e.Start)].KeptHere++
	}
	for i := range a.Columns {
		c := &a.Columns[i]
		c.Median, c.P95 = median(took[i]), slow(took[i])
		a.Busiest = max(a.Busiest, c.Runs())
	}
	return a
}

func (a *activity) busy(e runlog.Entry, now time.Time) {
	if e.Machine == "" {
		return
	}
	for i := range a.Columns {
		from, to := a.Columns[i].Start, now
		if i+1 < len(a.Columns) {
			to = a.Columns[i+1].Start
		}
		if e.Start.After(from) {
			from = e.Start
		}
		if e.End.Before(to) {
			to = e.End
		}
		if to.After(from) {
			a.Columns[i].Busy[e.Machine] += to.Sub(from)
		}
	}
}

func bucketAt(starts []time.Time, t time.Time) int {
	i, found := slices.BinarySearchFunc(starts, t, func(start, t time.Time) int { return start.Compare(t) })
	if !found {
		i--
	}
	return max(i, 0)
}

func bucketStarts(p period, now time.Time) []time.Time {
	since := now.Add(-p.length)
	y, m, d := since.Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	if !p.days {
		step := int(p.bucket / time.Hour)
		start = time.Date(y, m, d, since.Hour()/step*step, 0, 0, 0, now.Location())
	}
	var starts []time.Time
	for !start.After(now) {
		starts = append(starts, start)
		if p.days {
			start = start.AddDate(0, 0, 1)
		} else {
			start = start.Add(p.bucket)
		}
	}
	return starts
}
