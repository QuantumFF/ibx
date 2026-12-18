package dashboard

import (
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"time"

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

type runsView struct {
	Found []loggedRun
	Error string
}

func searchRuns(ops Operations, q url.Values) (any, error) {
	f, err := logFilter(q, foundRuns, time.Now())
	if err != nil {
		return runsView{Error: err.Error()}, nil
	}
	entries, err := ops.Log(f)
	if err != nil {
		return nil, err
	}
	v := runsView{Found: make([]loggedRun, len(entries))}
	for i, e := range entries {
		v.Found[len(entries)-1-i] = logged(e)
	}
	return v, nil
}

type runsChoices struct {
	Machines  []string
	Checkouts []string
}

func runsControls(ops Operations, _ url.Values) (any, error) {
	entries, err := ops.Log(runlog.Filter{})
	if err != nil {
		return nil, err
	}
	var c runsChoices
	for _, e := range entries {
		if e.Machine != "" {
			c.Machines = append(c.Machines, e.Machine)
		}
		if e.Checkout != "" {
			c.Checkouts = append(c.Checkouts, e.Checkout)
		}
	}
	slices.Sort(c.Machines)
	slices.Sort(c.Checkouts)
	c.Machines, c.Checkouts = slices.Compact(c.Machines), slices.Compact(c.Checkouts)
	return c, nil
}

type runView struct {
	ID          string
	Output      run.Output
	OutputError string
	Logged      *loggedRun
}

func (v runView) Running() bool {
	return v.OutputError == "" && !v.Output.Run.Finished
}

func loadRun(ops Operations, q url.Values) (any, error) {
	v := runView{ID: q.Get("id")}
	output, err := ops.Output(v.ID, outputTail)
	if err != nil {
		v.OutputError = err.Error()
	} else {
		v.Output = output
	}
	entries, err := ops.Log(runlog.Filter{Run: v.ID})
	if err != nil {
		return nil, err
	}
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].Run == v.ID {
			l := logged(entries[i])
			v.Logged = &l
			break
		}
	}
	return v, nil
}

func (s *Server) stopRun(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("id")
	query := url.Values{"id": {id}}
	if err := s.ops.Stop(id); err != nil {
		s.show(w, s.page("/run"), query, nil, problem(err), http.StatusBadGateway)
		return
	}
	s.done(w, r, "/run", query, "Stopped the Run "+id+".")
}
