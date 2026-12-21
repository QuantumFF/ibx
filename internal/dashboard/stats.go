package dashboard

import (
	"cmp"
	"slices"
	"strconv"
	"time"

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
	X     string
	Width string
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
	Dots      []dot
}

func (c column) Runs() int {
	return c.Succeeded + c.Failed
}

type dot struct {
	X, Y string
	Tone string
}

type activity struct {
	Columns []column
	Rows    int
	Top     int
	Busiest int
	Labels  []string
	Every   string
	Since   time.Time
}

func (a activity) PerDot() int {
	return a.Top / a.Rows
}

const (
	chartRows    = 10
	topShares    = 6
	topCommands  = 8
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

func phaseNames() []phase {
	all := make([]phase, len(phaseKinds))
	for i, k := range phaseKinds {
		all[i] = phase{Name: k.name, Tone: k.tone}
	}
	return all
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
	Phases    []phase
	Recent    []loggedRun
	Failures  []loggedRun
	machines  map[string]share
}

func (s stats) Machine(name string) share {
	return s.machines[name]
}

func gather(entries []runlog.Entry, p period, now time.Time) stats {
	since, before := now.Add(-p.length), now.Add(-2*p.length)
	var runs []runlog.Entry
	var s stats
	for _, e := range entries {
		switch {
		case e.Start.Before(before) || e.Start.After(now):
		case e.Kind == runlog.KindLocal && !e.Start.Before(since):
			s.Totals.KeptHere++
		case e.Kind != runlog.KindRun:
		case e.Start.Before(since):
			s.Totals.Before++
		default:
			runs = append(runs, e)
		}
	}
	s.Totals = summarize(runs, s.Totals)
	s.Activity = chart(runs, p, now)
	s.ByMachine = shares(runs, func(e runlog.Entry) string { return e.Machine }, 0)
	s.machines = map[string]share{}
	for _, m := range s.ByMachine {
		s.machines[m.Name] = m
	}
	s.ByProject = shares(runs, func(e runlog.Entry) string { return e.Project }, topShares)
	s.ByAgent = shares(runs, func(e runlog.Entry) string { return cmp.Or(e.Agent, "A person") }, topShares)
	s.Commands = shares(runs, func(e runlog.Entry) string { return e.Command }, topCommands)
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
	t.Median, t.Slowest = median(took), slices.Max(append(took, 0))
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
		r.Segments = append(r.Segments, segment{Name: k.name, Tone: k.tone, Took: d, X: decimal(at), Width: decimal(width), at: at, width: width})
		at += width
	}
	return r
}

func decimal(f float64) string {
	return strconv.FormatFloat(f, 'f', 2, 64)
}

func chart(runs []runlog.Entry, p period, now time.Time) activity {
	starts := bucketStarts(p, now)
	a := activity{Columns: make([]column, len(starts)), Rows: chartRows, Every: p.Every, Since: now.Add(-p.length)}
	for i, start := range starts {
		a.Columns[i].Start = start
	}
	a.Columns[0].Start = a.Since
	for _, e := range runs {
		i, found := slices.BinarySearchFunc(starts, e.Start, func(start, t time.Time) int { return start.Compare(t) })
		if !found {
			i--
		}
		if i < 0 {
			continue
		}
		if outcomeOf(e) == succeeded {
			a.Columns[i].Succeeded++
		} else {
			a.Columns[i].Failed++
		}
	}
	for _, c := range a.Columns {
		a.Busiest = max(a.Busiest, c.Runs())
	}
	scale := max(1, (a.Busiest+chartRows-1)/chartRows)
	a.Top = scale * chartRows
	for x := range a.Columns {
		c := &a.Columns[x]
		lit := (c.Runs() + scale - 1) / scale
		bad := min(lit, (c.Failed+scale-1)/scale)
		for y := range chartRows {
			tone := "off"
			switch {
			case y < lit-bad:
				tone = "ok"
			case y < lit:
				tone = "bad"
			}
			c.Dots = append(c.Dots, dot{X: decimal(float64(x) + 0.15), Y: decimal(float64(chartRows-1-y) + 0.15), Tone: tone})
		}
	}
	a.Labels = axisLabels(starts, p)
	return a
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

func axisLabels(starts []time.Time, p period) []string {
	layout := "15:00"
	switch {
	case p.days:
		layout = "Jan 2"
	case p.bucket > time.Hour:
		layout = "Mon 15:00"
	}
	picks := []int{0, len(starts) / 3, 2 * len(starts) / 3, len(starts) - 1}
	labels := make([]string, len(picks))
	for i, at := range picks {
		labels[i] = starts[at].Format(layout)
	}
	return labels
}
