package dashboard

import (
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/QuantumFF/ibx/internal/commandline"
	"github.com/QuantumFF/ibx/internal/dashboard/api"
	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/runlog"
)

const (
	recentRuns = 10
	outputTail = 256 << 10
	pastShown  = 30
)

func logFilter(q url.Values, now time.Time) (runlog.Filter, error) {
	f := runlog.Filter{Search: q.Get("command"), Machine: q.Get("machine"), Kind: runlog.Kind(q.Get("kind")), Limit: recentRuns}
	if n, err := strconv.Atoi(q.Get("n")); err == nil && n >= 0 {
		f.Limit = n
	}
	if c := q.Get("checkout"); c != "" {
		f.Checkout = filepath.Clean(c)
	}
	var err error
	if f.Since, err = runlog.ParseWhen(q.Get("since"), now); err != nil {
		return f, err
	}
	if f.Until, err = runlog.ParseWhen(q.Get("until"), now); err != nil {
		return f, err
	}
	return f, f.SetExit(q.Get("exit"))
}

func (s *Server) runs(q url.Values) (any, error) {
	all, err := s.ops.Log(runlog.Filter{})
	if err != nil {
		return nil, err
	}
	v := api.Runs{Found: []api.LoggedRun{}, Plot: api.Plot{Dots: []api.Dot{}}, Machines: []string{}, Checkouts: []string{}}
	for _, e := range all {
		if e.Machine != "" {
			v.Machines = append(v.Machines, e.Machine)
		}
		if e.Checkout != "" {
			v.Checkouts = append(v.Checkouts, e.Checkout)
		}
	}
	slices.Sort(v.Machines)
	slices.Sort(v.Checkouts)
	v.Machines, v.Checkouts = slices.Compact(v.Machines), slices.Compact(v.Checkouts)
	now := time.Now()
	f, err := logFilter(q, now)
	if err != nil {
		v.Problem = err.Error()
		return v, nil
	}
	runs, keptHere := matching(all, f)
	v.Matched, v.Plot = matched(runs, keptHere), plotOf(runs, f, now)
	found, err := s.ops.Log(f)
	if err != nil {
		return nil, err
	}
	for _, e := range slices.Backward(found) {
		v.Found = append(v.Found, loggedOf(e))
	}
	return v, nil
}

func matching(all []runlog.Entry, f runlog.Filter) (runs []runlog.Entry, keptHere int) {
	for _, e := range all {
		switch {
		case !f.Matches(e):
		case e.Kind == runlog.KindLocal:
			keptHere++
		default:
			runs = append(runs, e)
		}
	}
	return runs, keptHere
}

func matched(runs []runlog.Entry, keptHere int) api.Matched {
	t := summarize(runs, totals{})
	return api.Matched{Entries: len(runs) + keptHere, Runs: t.Runs, KeptHere: keptHere, Failed: t.Failed + t.Broke, MedianMs: ms(t.Median), SpentMs: ms(t.Spent)}
}

func loggedOf(e runlog.Entry) api.LoggedRun {
	return loggedJSON([]loggedRun{logged(e)})[0]
}

func (s *Server) run(q url.Values) (any, error) {
	v := api.Run{ID: q.Get("id")}
	if output, err := s.ops.Output(v.ID, outputTail); err != nil {
		v.Unread = err.Error()
	} else {
		v.Output = outputOf(output)
	}
	entries, err := s.ops.Log(runlog.Filter{})
	if err != nil {
		return nil, err
	}
	for _, e := range slices.Backward(entries) {
		if e.Run == v.ID {
			l := loggedOf(e)
			v.Logged = &l
			break
		}
	}
	v.History = pastRuns(entries, v)
	return v, nil
}

func pastRuns(entries []runlog.Entry, shown api.Run) []api.PastRun {
	past := []api.PastRun{}
	title, project := "", ""
	switch {
	case shown.Logged != nil:
		title, project = shown.Logged.Title, shown.Logged.Project
	case shown.Output != nil:
		title = shown.Output.Title
	default:
		return past
	}
	for _, e := range slices.Backward(entries) {
		if len(past) == pastShown {
			break
		}
		if e.Kind == runlog.KindRun && (project == "" || e.Project == project) && commandline.Title(e.Command) == title {
			past = append(past, api.PastRun{Run: e.Run, Start: e.Start, TookMs: ms(e.Duration()), Machine: e.Machine, Outcome: string(outcomeOf(e))})
		}
	}
	slices.Reverse(past)
	return past
}

func outputOf(o run.Output) *api.Output {
	v := &api.Output{Machine: o.Machine, Command: o.Run.Command, Title: commandline.Title(o.Run.Command), Checkout: o.Run.Dir, From: o.Run.From, Reason: o.Run.Reason, Started: o.Run.Started, Finished: o.Run.Finished, Skipped: o.Skipped, Chunks: make([]api.Chunk, len(o.Chunks))}
	for i, c := range o.Chunks {
		v.Chunks[i] = api.Chunk{Stderr: c.Stderr, Text: c.Text}
	}
	if o.Result != nil {
		exit := o.Result.ExitCode
		v.Exit, v.Ending = &exit, string(o.Result.Ending)
	}
	return v
}

func (s *Server) stopRun(stop api.Stop) (string, error) {
	if err := s.ops.Stop(stop.Run); err != nil {
		return "", err
	}
	return "Stopped the Run " + stop.Run, nil
}
