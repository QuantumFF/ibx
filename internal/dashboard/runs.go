package dashboard

import (
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/QuantumFF/ibx/internal/dashboard/api"

	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/runlog"
)

const (
	foundRuns  = 100
	outputTail = 256 << 10
)

func logFilter(q url.Values, limit int, now time.Time) (runlog.Filter, error) {
	f := runlog.Filter{Search: q.Get("command"), Machine: q.Get("machine"), Limit: limit}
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
	v := api.Runs{Found: []api.LoggedRun{}, Machines: []string{}, Checkouts: []string{}}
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
	f, err := logFilter(q, foundRuns, time.Now())
	if err != nil {
		v.Problem = err.Error()
		return v, nil
	}
	found, err := s.ops.Log(f)
	if err != nil {
		return nil, err
	}
	for _, e := range slices.Backward(found) {
		v.Found = append(v.Found, loggedOf(e))
	}
	return v, nil
}

func loggedOf(e runlog.Entry) api.LoggedRun {
	l := api.LoggedRun{
		Run: e.Run, Kind: string(e.Kind), Command: e.Command, Machine: e.Machine, Checkout: e.Checkout, Project: e.Project,
		Agent: e.Agent, Sender: e.Sender, Reason: e.Reason, Error: e.Error, Start: e.Start, Millis: float64(e.Duration().Milliseconds()),
		Exit: e.ExitCode, Outcome: string(outcomeOf(e)), Memory: e.Memory, Rejoined: e.Rejoined, Lost: e.Lost, Moved: e.Moved,
		Repeats: e.Repeats, Phases: []api.Phase{},
	}
	if e.Timing == nil {
		return l
	}
	for _, k := range phaseKinds {
		if m := k.took(*e.Timing); m > 0 {
			l.Phases = append(l.Phases, api.Phase{Name: k.name, Tone: k.tone, Millis: float64(m)})
		}
	}
	return l
}

func (s *Server) run(q url.Values) (any, error) {
	v := api.Run{ID: q.Get("id")}
	if output, err := s.ops.Output(v.ID, outputTail); err != nil {
		v.Unread = err.Error()
	} else {
		v.Output = outputOf(output)
	}
	entries, err := s.ops.Log(runlog.Filter{Run: v.ID})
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
	return v, nil
}

func outputOf(o run.Output) *api.Output {
	v := &api.Output{Machine: o.Machine, Command: o.Run.Command, Finished: o.Run.Finished, Skipped: o.Skipped, Chunks: make([]api.Chunk, len(o.Chunks))}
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
