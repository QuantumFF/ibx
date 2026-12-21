package dashboard_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/chooser"
	"github.com/QuantumFF/ibx/internal/dashboard"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/machine"
	"github.com/QuantumFF/ibx/internal/readings"
	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/sudo"
)

type pool struct{}

func (pool) Machines() ([]run.MachineStatus, error) {
	return []run.MachineStatus{{
		Name:    "desk",
		Reached: true,
		Room:    chooser.RoomFree,
		State:   "desk can take Runs, with 7 of 8 cores and 14 GiB of memory free",
		Report: &helper.Report{Cores: 8, Load: 1, Memory: readings.Memory{Total: 16 << 30, Available: 14 << 30}, Runs: []helper.RunInfo{
			{Run: "r1", Command: "make test", From: "laptop", Reason: "desk had the most free room"},
		}},
	}}, nil
}

func (pool) Queue() ([]run.Queued, error) { return nil, nil }

func (pool) MoveInQueue(string, int) error { return nil }

func (pool) Log(runlog.Filter) ([]runlog.Entry, error) { return nil, nil }

func (pool) MachineSettings() ([]machine.Configured, error) { return nil, nil }

func (pool) ChangeMachine(string, ...helper.SettingChange) (helper.Settings, error) {
	return helper.Settings{}, nil
}

func (pool) SuggestMachines() (machine.Suggestions, error) { return machine.Suggestions{}, nil }

func (pool) CheckMachine(name string) (machine.Report, error) { return machine.Report{Name: name}, nil }

func (pool) AddMachine(machine.Report) (machine.TestResult, error) { return machine.TestResult{}, nil }

func (pool) DeclineMachine(machine.Report) {}

func (pool) RemoveMachine(string, bool) error { return nil }

func (pool) Stop(id string) error { return errors.New("no Machine in the Pool has the Run " + id) }

func (pool) Output(id string, tail int64) (run.Output, error) {
	return run.Output{}, errors.New("no Machine in the Pool keeps the output of the Run " + id)
}

func (pool) Approvals() ([]approval.Request, error) { return nil, nil }

func (pool) Approve(id, _ string) (approval.Request, error) {
	return approval.Request{}, approval.ErrNotWaiting
}

func (pool) AfterApproval(string) (sudo.Followup, error) { return sudo.Followup{}, nil }

func (pool) KeepSudoPassword(string, string, bool) (string, bool, error) { return "", false, nil }

func (pool) Projects() ([]dashboard.ProjectState, error) { return nil, nil }

func (pool) SaveSettings(string, []byte) (string, error) { return "", nil }

func (pool) SetSecret(string, string, string) (string, error) { return "", nil }

func (pool) DeleteSecret(string, string) (string, error) { return "", nil }

func (pool) Allow(string, string) (string, error) { return "", nil }

func (pool) Withdraw(string, string) (string, error) { return "", nil }

type served struct {
	server *dashboard.Server
	done   chan error
}

func serve(t *testing.T, o dashboard.Options) served {
	t.Helper()
	return serveWith(t, pool{}, o)
}

func serveWith(t *testing.T, ops dashboard.Operations, o dashboard.Options) served {
	t.Helper()
	s, err := dashboard.Listen(ops, o)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve() }()
	t.Cleanup(func() { _ = s.Close() })
	return served{server: s, done: done}
}

type session struct {
	client *http.Client
	root   string
}

func open(t *testing.T, ops dashboard.Operations, o dashboard.Options) session {
	t.Helper()
	s := serveWith(t, ops, o)
	c := browser(t)
	if status, body := get(t, c, s.server.Link(), nil); status != http.StatusOK {
		t.Fatalf("the opening link answered %d\n%s", status, body)
	}
	return session{client: c, root: base(t, s.server.Link())}
}

func (s session) get(t *testing.T, path string) (int, string) {
	t.Helper()
	return get(t, s.client, s.root+path, nil)
}

func (s session) page(t *testing.T, path string) string {
	t.Helper()
	status, body := s.get(t, path)
	if status != http.StatusOK {
		t.Fatalf("%s answered %d\n%s", path, status, body)
	}
	return body
}

func (s session) send(t *testing.T, c *http.Client, path string, form url.Values) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, s.root+path, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", s.root)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func (s session) post(t *testing.T, path string, form url.Values) (int, string) {
	t.Helper()
	resp := s.send(t, s.client, path, form)
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func (s session) act(t *testing.T, path string, body any) (int, string) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, s.root+path, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", s.root)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(answer)
}

func (s session) redirect(t *testing.T, path string, form url.Values) (int, string) {
	t.Helper()
	c := *s.client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp := s.send(t, &c, path, form)
	_ = resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location")
}

func defaults() dashboard.Options {
	return dashboard.Options{Refresh: 50 * time.Millisecond, Linger: time.Minute, FirstVisit: time.Minute}
}

func fromTerminal() dashboard.Options {
	o := defaults()
	o.Approve = true
	return o
}

func browser(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, Timeout: 10 * time.Second}
}

func get(t *testing.T, c *http.Client, link string, header http.Header) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, link, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func base(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	return u.Scheme + "://" + u.Host
}

func TestTheLinkListensOnLoopbackOnly(t *testing.T) {
	s := serve(t, defaults())
	u, err := url.Parse(s.server.Link())
	if err != nil {
		t.Fatal(err)
	}
	if u.Hostname() != "127.0.0.1" {
		t.Errorf("the link %s points at %s, want 127.0.0.1", u, u.Hostname())
	}
}

func TestTheOpeningLinkShowsThePool(t *testing.T) {
	s := serve(t, defaults())
	status, body := get(t, browser(t), s.server.Link(), nil)
	if status != http.StatusOK {
		t.Fatalf("the opening link answered %d\n%s", status, body)
	}
	for _, want := range []string{"desk can take Runs", "load 1.0 on 8 cores, 14.0 GiB of 16.0 GiB memory free", "make test", "desk had the most free room"} {
		if !strings.Contains(body, want) {
			t.Errorf("the page doesn't say %q\n%s", want, body)
		}
	}
}

func TestRequestsWithoutTheSecretAreRefused(t *testing.T) {
	s := serve(t, defaults())
	root := base(t, s.server.Link())
	for _, path := range []string{"/", "/api/machines", "/events?page=/", "/?key=wrong"} {
		if status, _ := get(t, browser(t), root+path, nil); status != http.StatusForbidden {
			t.Errorf("%s without the secret answered %d, want %d", path, status, http.StatusForbidden)
		}
	}
}

func TestRequestsFromAnotherOriginAreRefused(t *testing.T) {
	s := serve(t, defaults())
	c := browser(t)
	if status, _ := get(t, c, s.server.Link(), nil); status != http.StatusOK {
		t.Fatalf("the opening link answered %d", status)
	}
	root := base(t, s.server.Link())
	tests := map[string]http.Header{
		"another Origin":  {"Origin": {"http://evil.example"}},
		"another site":    {"Sec-Fetch-Site": {"cross-site"}},
		"another Host":    {"Host": {"evil.example"}},
		"another port":    {"Origin": {"http://127.0.0.1:1"}},
		"a loopback name": {"Host": {"localhost"}},
	}
	for name, header := range tests {
		t.Run(name, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodGet, root+"/api/machines", nil)
			for k, v := range header {
				req.Header[k] = v
			}
			if host := header.Get("Host"); host != "" {
				req.Host = host
			}
			resp, err := c.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Errorf("answered %d, want %d", resp.StatusCode, http.StatusForbidden)
			}
		})
	}
	if status, _ := get(t, c, root+"/api/machines", http.Header{"Origin": {root}, "Sec-Fetch-Site": {"same-origin"}}); status != http.StatusOK {
		t.Errorf("a same-origin request answered %d, want 200", status)
	}
}

func TestTheAPIGivesTheMachines(t *testing.T) {
	s := serve(t, defaults())
	c := browser(t)
	get(t, c, s.server.Link(), nil)
	status, body := get(t, c, base(t, s.server.Link())+"/api/machines", nil)
	var machines []run.MachineStatus
	if err := json.Unmarshal([]byte(body), &machines); err != nil || status != http.StatusOK {
		t.Fatalf("answered %d %q: %v", status, body, err)
	}
	if len(machines) != 1 || machines[0].Name != "desk" || machines[0].Report.Runs[0].Reason != "desk had the most free room" {
		t.Errorf("got %+v", machines)
	}
}

func TestTheServerStopsWhenThePageCloses(t *testing.T) {
	o := defaults()
	o.Linger = 100 * time.Millisecond
	s := serve(t, o)
	c := browser(t)
	get(t, c, s.server.Link(), nil)
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base(t, s.server.Link())+"/events?page=/", nil)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "event: live") {
		t.Fatalf("the events stream began with %q: %v", line, err)
	}
	select {
	case err := <-s.done:
		t.Fatalf("the server stopped while the page was open: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	cancel()
	_ = resp.Body.Close()
	select {
	case err := <-s.done:
		if err != nil {
			t.Errorf("Serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server still runs after the page closed")
	}
}

func TestTheServerStopsWhenNobodyOpensTheLink(t *testing.T) {
	o := defaults()
	o.FirstVisit = 100 * time.Millisecond
	s := serve(t, o)
	select {
	case err := <-s.done:
		if err != nil {
			t.Errorf("Serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server still runs though nobody opened the link")
	}
}

type busyPool struct {
	pool
}

func (busyPool) Approvals() ([]approval.Request, error) {
	return []approval.Request{{ID: "sudo-1"}}, nil
}

func (busyPool) Log(runlog.Filter) ([]runlog.Entry, error) {
	start := time.Now().Add(-time.Hour)
	ok, bad := 0, 2
	return []runlog.Entry{
		{Kind: runlog.KindRun, Run: "a1", Start: start, End: start.Add(4 * time.Second), Command: "make test", Machine: "desk", Agent: "claude", ExitCode: &ok,
			Timing: &runlog.Timing{Connect: 100, Push: 300, Command: 3500, Return: 100}},
		{Kind: runlog.KindRun, Run: "a2", Start: start.Add(time.Minute), End: start.Add(time.Minute + 2*time.Second), Command: "make lint", Machine: "desk", ExitCode: &bad},
	}, nil
}

func TestThePoolPageSummarisesThePoolAndTheLog(t *testing.T) {
	s := open(t, busyPool{}, defaults())
	body := s.page(t, "/")
	for _, want := range []string{
		"1 approval waits for you.",
		`<ui-meter value="13"`,
		`data-stat="succeeded"`, `<p class="stat-value">50<span class="stat-of">%</span></p>`,
		"1 failed",
		`<a href="/?period=24h" aria-current="true">24 hours</a>`,
		"make lint", "exit code 2",
		"Where the time went: Connecting 0.1 s, Sending files 0.3 s, The command 3.5 s, Bringing files back 0.1 s",
		"claude",
		`<span class="badge" data-tone="ok">Taking Runs</span>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the Pool page doesn't hold %q\n%s", want, body)
		}
	}
	if week := s.page(t, "/?period=7d"); !strings.Contains(week, `<a href="/?period=7d" aria-current="true">7 days</a>`) || !strings.Contains(week, "Runs per 4 hours") {
		t.Errorf("the 7 day period isn't chosen\n%s", week)
	}
}
