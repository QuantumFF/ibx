package dashboard_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type event struct {
	name string
	data string
}

func (s session) stream(t *testing.T, path string) <-chan event {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.root+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := *s.client
	c.Timeout = 0
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s answered %d", path, resp.StatusCode)
	}
	t.Cleanup(func() {
		cancel()
		_ = resp.Body.Close()
	})
	events := make(chan event, 16)
	go func() {
		defer close(events)
		var e event
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case line == "":
				events <- e
				e = event{}
			case strings.HasPrefix(line, "event: "):
				e.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				e.data += strings.TrimPrefix(line, "data: ")
			}
		}
	}()
	return events
}

func next(t *testing.T, events <-chan event) event {
	t.Helper()
	select {
	case e, ok := <-events:
		if !ok {
			t.Fatal("the events stream ended")
		}
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("the events stream sent nothing for 5 seconds")
	}
	return event{}
}

func quiet(t *testing.T, events <-chan event, d time.Duration) {
	t.Helper()
	select {
	case e := <-events:
		t.Errorf("the events stream sent %+v though nothing changed", e)
	case <-time.After(d):
	}
}

const appPolicy = "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'"

func TestTheAppAnswersItsPagesWithItsShell(t *testing.T) {
	s := open(t, newWaitingPool(), defaults())
	resp, err := s.client.Get(s.root + "/queue")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Errorf("/queue answered %d with %q, want the app's HTML shell", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if policy := resp.Header.Get("Content-Security-Policy"); !strings.HasPrefix(policy, appPolicy) {
		t.Errorf("/queue has the policy %q, want it to start with %q", policy, appPolicy)
	}
	if status, _ := s.get(t, "/queue/other"); status != http.StatusNotFound {
		t.Errorf("/queue/other answered %d, want %d", status, http.StatusNotFound)
	}
}

func TestEveryPagePathOpensTheAppsShell(t *testing.T) {
	s := open(t, newWaitingPool(), defaults())
	shell := s.page(t, "/")
	for _, path := range []string{"/queue", "/approvals", "/runs", "/run?id=a1", "/machines", "/projects", "/updates"} {
		if body := s.page(t, path); body != shell {
			t.Errorf("%s isn't the app's shell\n%s", path, body)
		}
	}
}

func TestTheServerRenderedDashboardIsGone(t *testing.T) {
	s := open(t, newWaitingPool(), fromTerminal())
	for _, gone := range []struct{ method, path string }{
		{http.MethodGet, "/static/style.css"},
		{http.MethodGet, "/static/live.js"},
		{http.MethodGet, "/static/icons.svg"},
		{http.MethodGet, "/static/ui-sdk/web.css"},
		{http.MethodGet, "/events?page=/queue"},
		{http.MethodGet, "/machines/manage"},
		{http.MethodPost, "/queue/move"},
		{http.MethodPost, "/projects/settings"},
		{http.MethodPost, "/projects/secrets/set"},
		{http.MethodPost, "/projects/secrets/delete"},
		{http.MethodPost, "/projects/permissions/allow"},
		{http.MethodPost, "/projects/permissions/withdraw"},
		{http.MethodPost, "/approvals/sudo-0123456789ab"},
		{http.MethodPost, "/approvals/password/desk"},
	} {
		var status int
		if gone.method == http.MethodGet {
			status, _ = s.get(t, gone.path)
		} else {
			status, _ = s.post(t, gone.path, url.Values{})
		}
		if status != http.StatusNotFound && (gone.method == http.MethodGet || status != http.StatusMethodNotAllowed) {
			t.Errorf("%s %s answered %d, want it gone", gone.method, gone.path, status)
		}
	}
}

func TestTheAppsRoutesNeedTheSecret(t *testing.T) {
	s := serveWith(t, newWaitingPool(), defaults())
	root := base(t, s.server.Link())
	for _, path := range []string{"/queue", "/assets/index.js", "/api/queue", "/events?api=/api/queue"} {
		if status, _ := get(t, browser(t), root+path, nil); status != http.StatusForbidden {
			t.Errorf("%s without the secret answered %d, want %d", path, status, http.StatusForbidden)
		}
	}
}

func TestTheEventsStreamSendsAnAPIsJSONOnlyWhenItChanges(t *testing.T) {
	p := newWaitingPool()
	s := open(t, p, defaults())
	events := s.stream(t, "/events?api=/api/queue")
	first := next(t, events)
	var queue []struct {
		Run      string `json:"run"`
		Position int    `json:"position"`
	}
	if err := json.Unmarshal([]byte(first.data), &queue); first.name != "data" || err != nil || len(queue) != 2 || queue[0].Run != "aa" {
		t.Fatalf("the stream began with %+v (%v), want the Queue's JSON", first, err)
	}
	quiet(t, events, 300*time.Millisecond)
	p.mu.Lock()
	p.queue = p.queue[1:]
	p.mu.Unlock()
	changed := next(t, events)
	if err := json.Unmarshal([]byte(changed.data), &queue); err != nil || len(queue) != 1 || queue[0].Run != "bb" {
		t.Errorf("after the Queue changed the stream sent %+v (%v)", changed, err)
	}
	quiet(t, events, 300*time.Millisecond)
}

func TestTheEventsStreamSaysWhatWentWrong(t *testing.T) {
	p := newWaitingPool()
	p.trouble = errors.New("tower didn't answer")
	s := open(t, p, defaults())
	events := s.stream(t, "/events?api=/api/queue")
	got := []event{next(t, events), next(t, events)}
	if got[0].name != "data" || !strings.Contains(got[0].data, `"run":"aa"`) {
		t.Errorf("the stream began with %+v, want what the Machines that answered gave", got[0])
	}
	if got[1] != (event{"problem", "tower didn't answer"}) {
		t.Errorf("the stream then sent %+v, want the problem", got[1])
	}
	p.mu.Lock()
	p.trouble = nil
	p.mu.Unlock()
	if e := next(t, events); e != (event{name: "problem"}) {
		t.Errorf("once the problem went away the stream sent %+v, want an empty problem", e)
	}
}

func TestTheEventsStreamRefusesWhatIsNotAnAPI(t *testing.T) {
	s := open(t, newWaitingPool(), defaults())
	for _, path := range []string{"/events?api=/api/nothing", "/events?api=/queue"} {
		if status, _ := s.get(t, path); status != http.StatusNotFound {
			t.Errorf("%s answered %d, want %d", path, status, http.StatusNotFound)
		}
	}
}

func TestTheServerStopsWhenTheAppCloses(t *testing.T) {
	o := defaults()
	o.Linger = 100 * time.Millisecond
	served := serveWith(t, newWaitingPool(), o)
	c := browser(t)
	get(t, c, served.server.Link(), nil)
	s := session{client: c, root: base(t, served.server.Link())}
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.root+"/events?api=/api/queue", nil)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(resp.Body).ReadString('\n'); err != nil || line != "event: data\n" {
		t.Fatalf("the events stream began with %q: %v", line, err)
	}
	select {
	case err := <-served.done:
		t.Fatalf("the server stopped while the app was open: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	cancel()
	_ = resp.Body.Close()
	select {
	case err := <-served.done:
		if err != nil {
			t.Errorf("Serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server still runs after the app closed")
	}
}
