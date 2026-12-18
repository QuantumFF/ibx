package dashboard_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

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

func TestTheRunsPageSearchesTheLog(t *testing.T) {
	h := &history{}
	s := serveWith(t, h, defaults())
	c := browser(t)
	get(t, c, s.server.Link(), nil)
	root := base(t, s.server.Link())

	status, body := get(t, c, root+"/runs?command=go+test&machine=desk&checkout=/src/app/&exit=failed&since=2026-12-18&until=2026-12-19T08:00", nil)
	if status != http.StatusOK {
		t.Fatalf("the Runs page answered %d\n%s", status, body)
	}
	f := h.lastSearch()
	if f.Search != "go test" || f.Machine != "desk" || f.Checkout != "/src/app" || !f.Failed ||
		!f.Since.Equal(time.Date(2026, 12, 18, 0, 0, 0, 0, time.Local)) || !f.Until.Equal(time.Date(2026, 12, 19, 8, 0, 0, 0, time.Local)) {
		t.Errorf("the page searched the log with %+v", f)
	}
	for _, want := range []string{`href="/run?id=a1"`, "go test ./...", "on desk", "took 1m30s", "exit code 1", "/src/app", `value="go test"`, `<option value="tower">`} {
		if !strings.Contains(body, want) {
			t.Errorf("the page doesn't hold %q\n%s", want, body)
		}
	}
	if strings.Index(body, "make lint") > strings.Index(body, "go test ./...") {
		t.Error("the page lists the older Run first")
	}

	_, body = get(t, c, root+"/runs?exit=often", nil)
	if !strings.Contains(body, `role="alert"`) || !strings.Contains(body, "not an exit code") {
		t.Errorf("a bad exit code didn't give a message\n%s", body)
	}
}

func TestTheAPISearchesTheLog(t *testing.T) {
	h := &history{}
	s := serveWith(t, h, defaults())
	c := browser(t)
	get(t, c, s.server.Link(), nil)
	root := base(t, s.server.Link())

	status, body := get(t, c, root+"/api/log?machine=tower&exit=0&n=5", nil)
	var entries []runlog.Entry
	if err := json.Unmarshal([]byte(body), &entries); err != nil || status != http.StatusOK {
		t.Fatalf("answered %d %q: %v", status, body, err)
	}
	if f := h.lastSearch(); f.Machine != "tower" || f.ExitCode == nil || *f.ExitCode != 0 || f.Limit != 5 {
		t.Errorf("the API searched the log with %+v", f)
	}
	if status, _ := get(t, c, root+"/api/log?since=yesterday", nil); status != http.StatusBadRequest {
		t.Errorf("a bad time answered %d, want %d", status, http.StatusBadRequest)
	}
}

func TestARunsPageShowsItsOutputAndStopsIt(t *testing.T) {
	h := &history{}
	s := serveWith(t, h, defaults())
	c := browser(t)
	get(t, c, s.server.Link(), nil)
	root := base(t, s.server.Link())

	status, body := get(t, c, root+"/run?id=a1", nil)
	if status != http.StatusOK {
		t.Fatalf("the Run's page answered %d\n%s", status, body)
	}
	for _, want := range []string{"go test ./...", "ok  pkg/a", `<span class="stderr">FAIL pkg/&lt;b&gt;`, `id="stop"`, "desk"} {
		if !strings.Contains(body, want) {
			t.Errorf("the page doesn't hold %q\n%s", want, body)
		}
	}

	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, _ := http.NewRequest(http.MethodPost, root+"/run/stop", strings.NewReader(url.Values{"id": {"a1"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", root)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if to, err := url.Parse(resp.Header.Get("Location")); err != nil || resp.StatusCode != http.StatusSeeOther || to.Path != "/run" || to.Query().Get("id") != "a1" || to.Query().Get("notice") == "" {
		t.Errorf("stopping answered %d to %q, want a redirect to the Run's page", resp.StatusCode, resp.Header.Get("Location"))
	}
	h.mu.Lock()
	if len(h.stopped) != 1 || h.stopped[0] != "a1" {
		t.Errorf("stopped %v, want a1", h.stopped)
	}
	h.mu.Unlock()
	c.CheckRedirect = nil

	_, body = get(t, c, root+"/run?id=a1", nil)
	if strings.Contains(body, `id="stop"`) || !strings.Contains(body, "exit code 143") {
		t.Errorf("the stopped Run's page still offers Stop or lacks its exit code\n%s", body)
	}

	_, body = get(t, c, root+"/run?id=b2", nil)
	for _, want := range []string{"no Machine in the Pool keeps the output of the Run b2", "make lint", "exit code 0"} {
		if !strings.Contains(body, want) {
			t.Errorf("the page of a Run without kept output doesn't hold %q\n%s", want, body)
		}
	}
}
