package dashboard_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/chooser"
	"github.com/QuantumFF/ibx/internal/dashboard"
	"github.com/QuantumFF/ibx/internal/dashboard/api"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/machine"
	"github.com/QuantumFF/ibx/internal/pairing"
	"github.com/QuantumFF/ibx/internal/readings"
	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/sudo"
	"github.com/QuantumFF/ibx/internal/update"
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

func (pool) Updates() (update.Status, error) { return update.Status{}, nil }

func (pool) InstallUpdate() (string, error) { return "", nil }

func (pool) RollBackUpdate() (string, error) { return "", nil }

func (pool) SetAutomaticUpdates(bool) (string, error) { return "", nil }

type served struct {
	server  *dashboard.Server
	devices pairing.Store
	tailnet *string
	done    chan error
}

func serveWith(t *testing.T, ops dashboard.Operations) served {
	t.Helper()
	tailnet := ""
	devices := pairing.NewStore(t.TempDir())
	s, err := dashboard.Listen(ops, dashboard.Options{
		Refresh: 50 * time.Millisecond, Host: "ibx.localhost", Version: "1.2.3", Devices: devices, Tailnet: func() (string, error) { return tailnet, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve() }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := s.Stop(ctx); err != nil {
			t.Errorf("stopping the server: %v", err)
		}
	})
	return served{server: s, devices: devices, tailnet: &tailnet, done: done}
}

type session struct {
	client *http.Client
	root   string
}

func (s served) visitor(t *testing.T) session {
	t.Helper()
	return session{client: browser(t), root: s.server.Address()}
}

func (s served) paired(t *testing.T) session {
	t.Helper()
	v := s.visitor(t)
	if status, body := v.act(t, "/api/pair", api.Pair{Code: s.code(t)}); status != http.StatusOK {
		t.Fatalf("pairing answered %d %q", status, body)
	}
	return v
}

func (s served) code(t *testing.T) string {
	t.Helper()
	code, err := s.devices.NewCode()
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func open(t *testing.T, ops dashboard.Operations) session {
	t.Helper()
	return serveWith(t, ops).paired(t)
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

var onLoopback = &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	return new(net.Dialer).DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
}}

func browser(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, Transport: onLoopback, Timeout: 10 * time.Second}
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

func TestTheServerHasAHostNameOfItsOwn(t *testing.T) {
	s := serveWith(t, pool{})
	if u, err := url.Parse(s.server.Address()); err != nil || u.Hostname() != "ibx.localhost" {
		t.Errorf("the server is at %s, want ibx.localhost: %v", s.server.Address(), err)
	}
}

func TestTheAPIGivesTheMachines(t *testing.T) {
	status, body := open(t, pool{}).get(t, "/api/machines")
	var machines []run.MachineStatus
	if err := json.Unmarshal([]byte(body), &machines); err != nil || status != http.StatusOK {
		t.Fatalf("answered %d %q: %v", status, body, err)
	}
	if len(machines) != 1 || machines[0].Name != "desk" || machines[0].Report.Runs[0].Reason != "desk had the most free room" {
		t.Errorf("got %+v", machines)
	}
}

type stuck struct {
	pool
	asked chan struct{}
	free  chan struct{}
}

func (s stuck) Queue() ([]run.Queued, error) {
	select {
	case s.asked <- struct{}{}:
	default:
	}
	<-s.free
	return nil, nil
}

func TestAStreamThatWaitsForAMachineStillEnds(t *testing.T) {
	for name, end := range map[string]func(t *testing.T, s served){
		"when its device is removed": func(t *testing.T, s served) {
			devices, err := s.devices.Devices()
			if err != nil || len(devices) != 1 {
				t.Fatalf("the devices are %+v: %v", devices, err)
			}
			if _, err := s.devices.Remove(devices[0].ID); err != nil {
				t.Fatal(err)
			}
		},
		"when the server stops": func(t *testing.T, s served) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if err := s.server.Stop(ctx); err != nil {
				t.Errorf("stopping: %v", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			ops := stuck{asked: make(chan struct{}, 1), free: make(chan struct{})}
			t.Cleanup(func() { close(ops.free) })
			s := serveWith(t, ops)
			v := s.paired(t)
			ended := make(chan error, 1)
			go func() {
				resp, err := v.client.Get(v.root + "/events?api=/api/queue")
				if err == nil {
					_, err = io.Copy(io.Discard, resp.Body)
					_ = resp.Body.Close()
				}
				ended <- err
			}()
			<-ops.asked
			end(t, s)
			select {
			case err := <-ended:
				if err != nil {
					t.Errorf("the stream ended with %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Error("the stream is still open")
			}
		})
	}
}

type panicking struct{ pool }

func (panicking) Queue() ([]run.Queued, error) { panic("no Queue") }

func TestAPanicInALoadIsAProblemOnItsStream(t *testing.T) {
	s := open(t, panicking{})
	events := s.stream(t, "/events?api=/api/queue")
	for e := next(t, events); e.name != "problem" || !strings.Contains(e.data, "no Queue"); e = next(t, events) {
		if e.name != "data" {
			t.Fatalf("the stream sent %+v, want the problem", e)
		}
	}
}

func TestStoppingTheServerEndsItsOpenStreams(t *testing.T) {
	s := serveWith(t, pool{})
	events := s.paired(t).stream(t, "/events?api=/api/queue")
	next(t, events)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := s.server.Stop(ctx); err != nil {
		t.Errorf("stopping with a page open: %v", err)
	}
	if err := <-s.done; err != nil {
		t.Errorf("Serve: %v", err)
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
