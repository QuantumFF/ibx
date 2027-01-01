package dashboard_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/dashboard/api"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/runlog"
)

type history struct {
	pool
	mu      sync.Mutex
	filters []runlog.Filter
	stopped []string
}

func exitCode(n int) *int { return &n }

var started = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

func (h *history) Log(f runlog.Filter) ([]runlog.Entry, error) {
	h.mu.Lock()
	h.filters = append(h.filters, f)
	h.mu.Unlock()
	return []runlog.Entry{
		{Kind: runlog.KindRun, Run: "a1", Command: "go test ./...", Machine: "desk", Checkout: "/src/app", Start: started, End: started.Add(90 * time.Second), ExitCode: exitCode(1)},
		{Kind: runlog.KindRun, Run: "b2", Command: "make lint", Machine: "tower", Checkout: "/src/web", Start: started.Add(time.Hour), End: started.Add(time.Hour + time.Second), ExitCode: exitCode(0)},
	}, nil
}

func (h *history) Stop(id string) error {
	if id != "a1" {
		return h.pool.Stop(id)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stopped = append(h.stopped, id)
	return nil
}

func (h *history) Output(id string, tail int64) (run.Output, error) {
	if id != "a1" {
		return h.pool.Output(id, tail)
	}
	h.mu.Lock()
	finished := len(h.stopped) > 0
	h.mu.Unlock()
	o := run.Output{Machine: "desk", Output: helper.Output{Kept: true, Run: helper.RunInfo{Run: "a1", Command: "go test ./...", Finished: finished}}, Chunks: []run.Chunk{{Text: "ok  pkg/a\n"}, {Stderr: true, Text: "FAIL pkg/<b>\n"}}}
	if finished {
		o.Result = &helper.Result{Run: "a1", ExitCode: 143, Ending: helper.Stopped}
	}
	return o, nil
}

func (h *history) lastSearch() runlog.Filter {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := len(h.filters) - 1; i >= 0; i-- {
		if h.filters[i].Limit > 0 {
			return h.filters[i]
		}
	}
	return runlog.Filter{}
}

type foundRuns struct {
	Found []struct {
		Run      string  `json:"run"`
		Command  string  `json:"command"`
		Machine  string  `json:"machine"`
		Checkout string  `json:"checkout"`
		Exit     *int    `json:"exit_code"`
		Outcome  string  `json:"outcome"`
		Millis   float64 `json:"took_ms"`
	} `json:"found"`
	Problem   string   `json:"problem"`
	Machines  []string `json:"machines"`
	Checkouts []string `json:"checkouts"`
}

func TestTheRunsAPISearchesTheLogWithTheLogAPIsFilters(t *testing.T) {
	h := &history{}
	s := open(t, h)
	filters := "command=go+test&machine=desk&checkout=/src/app/&exit=failed&since=2026-12-18&until=2026-12-19T08:00"

	s.get(t, "/api/runs?"+filters)
	if f := h.lastSearch(); f.Limit != 10 {
		t.Errorf("/api/runs without n searched for %d Runs, want the 10 that /api/log searches for", f.Limit)
	}
	status, body := s.get(t, "/api/runs?n=100&"+filters)
	var runs foundRuns
	if err := json.Unmarshal([]byte(body), &runs); status != http.StatusOK || err != nil {
		t.Fatalf("/api/runs answered %d %q: %v", status, body, err)
	}
	f := h.lastSearch()
	if f.Search != "go test" || f.Machine != "desk" || f.Checkout != "/src/app" || !f.Failed || f.Limit != 100 ||
		!f.Since.Equal(time.Date(2026, 12, 18, 0, 0, 0, 0, time.Local)) || !f.Until.Equal(time.Date(2026, 12, 19, 8, 0, 0, 0, time.Local)) {
		t.Errorf("the API searched the log with %+v", f)
	}
	if len(runs.Found) != 2 || runs.Found[0].Run != "b2" || runs.Found[1].Run != "a1" {
		t.Fatalf("found %+v, want the newest Run first", runs.Found)
	}
	a1 := runs.Found[1]
	if a1.Command != "go test ./..." || a1.Machine != "desk" || a1.Checkout != "/src/app" || a1.Exit == nil || *a1.Exit != 1 || a1.Outcome != "failed" || a1.Millis != 90000 {
		t.Errorf("the API gives the Run a1 as %+v", a1)
	}
	if !slices.Equal(runs.Machines, []string{"desk", "tower"}) || !slices.Equal(runs.Checkouts, []string{"/src/app", "/src/web"}) {
		t.Errorf("the API offers the Machines %q and Checkouts %q", runs.Machines, runs.Checkouts)
	}

	_, body = s.get(t, "/api/log?n=100&"+filters)
	var entries []runlog.Entry
	if err := json.Unmarshal([]byte(body), &entries); err != nil || len(entries) != 2 || entries[0].Run != runs.Found[1].Run || entries[1].Run != runs.Found[0].Run {
		t.Errorf("/api/log found %+v, want the same Runs as /api/runs, oldest first: %v", entries, err)
	}

	status, body = s.get(t, "/api/runs?exit=often")
	if err := json.Unmarshal([]byte(body), &runs); status != http.StatusOK || err != nil || !strings.Contains(runs.Problem, "not an exit code") || len(runs.Machines) != 2 {
		t.Errorf("a bad exit code answered %d %q, want the problem and the choices: %v", status, body, err)
	}
}

func TestTheRunsPagesAreTheApps(t *testing.T) {
	s := open(t, &history{})
	for _, path := range []string{"/runs?exit=failed", "/run?id=a1"} {
		resp, err := s.client.Get(s.root + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || strings.Contains(string(body), "go test ./...") {
			t.Errorf("%s answered %d with the Run in its HTML, want the app's shell", path, resp.StatusCode)
		}
	}
}

func TestTheAPISearchesTheLog(t *testing.T) {
	h := &history{}
	s := open(t, h)

	status, body := s.get(t, "/api/log?machine=tower&exit=0&n=5")
	var entries []runlog.Entry
	if err := json.Unmarshal([]byte(body), &entries); err != nil || status != http.StatusOK {
		t.Fatalf("answered %d %q: %v", status, body, err)
	}
	if f := h.lastSearch(); f.Machine != "tower" || f.ExitCode == nil || *f.ExitCode != 0 || f.Limit != 5 {
		t.Errorf("the API searched the log with %+v", f)
	}
	if status, _ := s.get(t, "/api/log?since=yesterday"); status != http.StatusBadRequest {
		t.Errorf("a bad time answered %d, want %d", status, http.StatusBadRequest)
	}
}

type shownRun struct {
	ID     string `json:"id"`
	Output *struct {
		Machine  string `json:"machine"`
		Command  string `json:"command"`
		Finished bool   `json:"finished"`
		Exit     *int   `json:"exit"`
		Ending   string `json:"ending"`
		Chunks   []struct {
			Stderr bool   `json:"stderr"`
			Text   string `json:"text"`
		} `json:"chunks"`
	} `json:"output"`
	Unread string `json:"unread"`
	Logged *struct {
		Command string `json:"command"`
		Exit    *int   `json:"exit_code"`
	} `json:"logged"`
}

func runOf(t *testing.T, s session, id string) shownRun {
	t.Helper()
	status, body := s.get(t, "/api/run?id="+id)
	var r shownRun
	if err := json.Unmarshal([]byte(body), &r); status != http.StatusOK || err != nil {
		t.Fatalf("/api/run?id=%s answered %d %q: %v", id, status, body, err)
	}
	return r
}

func TestTheRunAPIGivesItsOutputAndItsLogEntry(t *testing.T) {
	s := open(t, &history{})

	r := runOf(t, s, "a1")
	if r.ID != "a1" || r.Output == nil || r.Output.Machine != "desk" || r.Output.Command != "go test ./..." || r.Output.Finished || r.Output.Exit != nil {
		t.Fatalf("the running Run a1 is %+v", r)
	}
	if c := r.Output.Chunks; len(c) != 2 || c[0].Stderr || c[0].Text != "ok  pkg/a\n" || !c[1].Stderr || c[1].Text != "FAIL pkg/<b>\n" {
		t.Errorf("the output of a1 is %+v", c)
	}

	r = runOf(t, s, "b2")
	if r.Output != nil || !strings.Contains(r.Unread, "no Machine in the Pool keeps the output of the Run b2") {
		t.Errorf("the Run b2 without kept output is %+v", r)
	}
	if r.Logged == nil || r.Logged.Command != "make lint" || r.Logged.Exit == nil || *r.Logged.Exit != 0 {
		t.Errorf("the Run b2 has the log entry %+v", r.Logged)
	}
}

func TestStoppingARunSaysSo(t *testing.T) {
	h := &history{}
	s := open(t, h)

	status, body := s.act(t, "/api/run/stop", map[string]any{"run": "a1"})
	if status != http.StatusOK || strings.TrimSpace(body) != `{"notice":"Stopped the Run a1"}` {
		t.Errorf("stopping answered %d %q, want the status line's text", status, body)
	}
	h.mu.Lock()
	if !slices.Equal(h.stopped, []string{"a1"}) {
		t.Errorf("stopped %v, want a1", h.stopped)
	}
	h.mu.Unlock()
	if r := runOf(t, s, "a1"); !r.Output.Finished || r.Output.Exit == nil || *r.Output.Exit != 143 || r.Output.Ending != "stopped" {
		t.Errorf("the stopped Run is %+v", r.Output)
	}
}

func TestStoppingARunThatIsNotThereSaysWhy(t *testing.T) {
	h := &history{}
	s := open(t, h)

	status, body := s.act(t, "/api/run/stop", map[string]any{"run": "zz"})
	if status != http.StatusConflict || strings.TrimSpace(body) != "no Machine in the Pool has the Run zz" {
		t.Errorf("stopping an unknown Run answered %d %q, want %d and the reason", status, body, http.StatusConflict)
	}
	status, body = s.act(t, "/api/run/stop", map[string]any{"run": 7})
	if status != http.StatusBadRequest || !strings.Contains(body, "run") {
		t.Errorf("stopping with a Run that isn't text answered %d %q, want %d and the reason", status, body, http.StatusBadRequest)
	}
	if status, _ := s.post(t, "/run/stop", url.Values{"id": {"a1"}}); status != http.StatusNotFound && status != http.StatusMethodNotAllowed {
		t.Errorf("the old stop form answered %d", status)
	}
	if len(h.stopped) != 0 {
		t.Errorf("stopped %v, want nothing", h.stopped)
	}
}

type longHistory struct{ pool }

func (longHistory) Log(f runlog.Filter) ([]runlog.Entry, error) {
	var found []runlog.Entry
	add := func(e runlog.Entry) {
		if f.Matches(e) {
			found = append(found, e)
		}
	}
	for i := range 40 {
		at := started.Add(time.Duration(i) * time.Minute)
		add(runlog.Entry{Kind: runlog.KindRun, Run: "test" + strconv.Itoa(i), Command: "cd /src/app && go test ./...", Project: "app", Machine: "desk", Start: at, End: at.Add(time.Duration(i+1) * time.Second), ExitCode: exitCode(i % 2)})
	}
	add(runlog.Entry{Kind: runlog.KindRun, Run: "other", Command: "go test ./...", Project: "web", Machine: "desk", Start: started, End: started.Add(time.Second), ExitCode: exitCode(0)})
	add(runlog.Entry{Kind: runlog.KindLocal, Command: "adb devices", Start: started, End: started})
	if f.Limit > 0 && len(found) > f.Limit {
		found = found[len(found)-f.Limit:]
	}
	return found, nil
}

func TestTheRunsAPISumsUpEveryMatchAndSeparatesWhatStayedHere(t *testing.T) {
	s := open(t, longHistory{})
	for query, want := range map[string]api.Matched{
		"":                      {Entries: 42, Runs: 41, Failed: 20, KeptHere: 1, MedianMs: 20000, SpentMs: 821000},
		"kind=run&command=cd":   {Entries: 40, Runs: 40, Failed: 20, MedianMs: 20500, SpentMs: 820000},
		"kind=local&n=5":        {Entries: 1, KeptHere: 1},
		"kind=run&exit=failed&": {Entries: 20, Runs: 20, Failed: 20, MedianMs: 21000, SpentMs: 420000},
	} {
		_, body := s.get(t, "/api/runs?"+query)
		var found api.Runs
		if err := json.Unmarshal([]byte(body), &found); err != nil || found.Matched != want {
			t.Errorf("/api/runs?%s matched %+v, want %+v: %v", query, found.Matched, want, err)
		}
	}
}

func TestTheRunAPIGivesTheLastRunsOfTheSameCommandInTheProject(t *testing.T) {
	s := open(t, longHistory{})
	_, body := s.get(t, "/api/run?id=test39")
	var r api.Run
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatal(err)
	}
	if r.Logged == nil || r.Logged.Title != "go test ./..." {
		t.Errorf("the Run is %+v, want the title go test ./...", r.Logged)
	}
	if len(r.History) != 30 || r.History[0].Run != "test10" || r.History[29].Run != "test39" || r.History[29].Outcome != "failed" || r.History[29].TookMs != 40000 {
		t.Errorf("the history has %d Runs, %+v, want test10 to test39", len(r.History), r.History)
	}
}

func runsOf(t *testing.T, s session, query string) api.Runs {
	t.Helper()
	status, body := s.get(t, "/api/runs?"+query)
	var found api.Runs
	if err := json.Unmarshal([]byte(body), &found); err != nil || status != http.StatusOK {
		t.Fatalf("/api/runs?%s answered %d %q: %v", query, status, body, err)
	}
	return found
}

func TestTheRunsAPIPlotsEveryMatchHoweverFewItLists(t *testing.T) {
	s := open(t, longHistory{})
	found := runsOf(t, s, "kind=run&command=cd&n=5&since=2026-12-18T09:00:00Z&until=2026-12-18T10:00:00Z")
	if len(found.Found) != 5 {
		t.Fatalf("listed %d Runs, want the 5 asked for", len(found.Found))
	}
	if len(found.Plot.Dots) != 40 {
		t.Errorf("plotted %d Runs, want all 40 that match", len(found.Plot.Dots))
	}
}

func TestTheRunsAPIPlotsTheWholeTimeAskedFor(t *testing.T) {
	s := open(t, longHistory{})
	since, until := started.Add(-24*time.Hour), started.Add(24*time.Hour)
	p := runsOf(t, s, "kind=run&since="+since.Format(time.RFC3339)+"&until="+until.Format(time.RFC3339)).Plot
	const slack = 20 * time.Minute
	if p.From.After(since) || since.Sub(p.From) > slack || p.To.Before(until) || p.To.Sub(until) > slack {
		t.Errorf("the plot runs from %v to %v, want %v to %v", p.From, p.To, since, until)
	}
}

type busyHistory struct{ pool }

func (busyHistory) Log(f runlog.Filter) ([]runlog.Entry, error) {
	var found []runlog.Entry
	for i := range 5000 {
		at := started.Add(time.Duration(i) * time.Second / 100)
		code := 0
		if i == 2500 {
			code = 1
		}
		e := runlog.Entry{Kind: runlog.KindRun, Run: "r" + strconv.Itoa(i), Command: "go test ./...", Machine: "desk", Start: at, End: at.Add(time.Minute), ExitCode: exitCode(code)}
		if f.Matches(e) {
			found = append(found, e)
		}
	}
	return found, nil
}

func TestRunsThatWouldCoverEachOtherArePlottedOnceAndAFailureStays(t *testing.T) {
	s := open(t, busyHistory{})
	p := runsOf(t, s, "kind=run&n=1&since=2026-12-18T00:00:00Z&until=2026-12-19T00:00:00Z").Plot
	failed := slices.IndexFunc(p.Dots, func(d api.Dot) bool { return d.Outcome == "failed" })
	if len(p.Dots) > 4 || failed < 0 || p.Dots[failed].Run != "r2500" {
		t.Errorf("plotted %+v, want a few dots with the failed Run r2500 among them", p.Dots)
	}
}
