package dashboard_test

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/sudo"
)

type waiting struct {
	pool
	mu      sync.Mutex
	granted []string
	kept    []string
	needs   bool
}

func (w *waiting) Approvals() ([]approval.Request, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.granted) > 0 {
		return nil, nil
	}
	grant := func(answer string) func() error {
		return func() error { w.granted = append(w.granted, answer); return nil }
	}
	return []approval.Request{{
		ID:      "sudo-0123456789ab",
		Summary: "a sudo command in the Setup Script, to run on desk",
		Detail:  "sudo apk add <nodejs> && echo \"done\"\n",
		Grant:   grant("y"),
		Also:    []approval.Choice{{Answer: "a", Means: "yes, on every Machine, later ones included", Grant: grant("a")}},
		Machine: "desk",
	}}, nil
}

func (w *waiting) Approve(id, answer string) (approval.Request, error) {
	requests, _ := w.Approvals()
	r, err := approval.Find(requests, id)
	if err != nil {
		return r, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return r, approval.Give(r, answer)
}

func (w *waiting) AfterApproval(machine string) (sudo.Followup, error) {
	if !w.needs {
		return sudo.Followup{}, nil
	}
	return sudo.Followup{Ask: &sudo.PasswordStep{Machine: machine, Intro: "ibx saves it in your keyring unless you say no."}}, nil
}

func (w *waiting) KeepSudoPassword(machine, password string, save bool) (string, bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if password != "right" {
		return "That password didn't work for sudo on " + machine + ".", false, nil
	}
	w.kept = append(w.kept, machine+" "+password+" "+map[bool]string{true: "saved", false: "not saved"}[save])
	return "Saved in your keyring.", true, nil
}

func post(t *testing.T, c *http.Client, link, path string, form url.Values) (int, string) {
	t.Helper()
	root := base(t, link)
	req, err := http.NewRequest(http.MethodPost, root+path, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", root)
	return send(t, c, req)
}

func send(t *testing.T, c *http.Client, req *http.Request) (int, string) {
	t.Helper()
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func TestTheApprovalsPageShowsTheExactTextAndApprovesIt(t *testing.T) {
	w := &waiting{}
	o := defaults()
	o.Approve = true
	s := serveWith(t, w, o)
	c := browser(t)
	get(t, c, s.server.Link(), nil)
	status, body := get(t, c, base(t, s.server.Link())+"/approvals/", nil)
	if status != http.StatusOK || !strings.Contains(body, "sudo apk add &lt;nodejs&gt; &amp;&amp; echo &#34;done&#34;") {
		t.Fatalf("the Approvals page answered %d without the exact text:\n%s", status, body)
	}
	if !strings.Contains(body, "Approve on every Machine, later ones included") {
		t.Errorf("the page doesn't offer every Machine:\n%s", body)
	}

	status, body = post(t, c, s.server.Link(), "/approvals/sudo-0123456789ab", url.Values{"answer": {"a"}})
	if status != http.StatusOK || !strings.Contains(body, "Approved: a sudo command in the Setup Script") || !strings.Contains(body, "Nothing waits for approval.") {
		t.Errorf("approving answered %d:\n%s", status, body)
	}
	if len(w.granted) != 1 || w.granted[0] != "a" {
		t.Errorf("granted %v, want every Machine", w.granted)
	}
}

func TestTheApprovalsPageAsksForTheSudoPasswordAfterApproving(t *testing.T) {
	w := &waiting{}
	w.needs = true
	o := defaults()
	o.Approve = true
	s := serveWith(t, w, o)
	c := browser(t)
	get(t, c, s.server.Link(), nil)

	_, body := post(t, c, s.server.Link(), "/approvals/sudo-0123456789ab", url.Values{"answer": {"y"}})
	if !strings.Contains(body, `id="password-desk"`) || !strings.Contains(body, "ibx saves it in your keyring unless you say no.") {
		t.Fatalf("after approving, the page doesn't ask for the password:\n%s", body)
	}
	_, body = post(t, c, s.server.Link(), "/approvals/password/desk", url.Values{"password": {"wrong"}, "save": {"yes"}})
	if !strings.Contains(body, "didn&#39;t work") || !strings.Contains(body, `id="password-desk"`) {
		t.Errorf("a wrong password didn't ask again:\n%s", body)
	}
	_, body = post(t, c, s.server.Link(), "/approvals/password/desk", url.Values{"password": {"right"}})
	if strings.Contains(body, `id="password-desk"`) || len(w.kept) != 1 || w.kept[0] != "desk right not saved" {
		t.Errorf("kept %v; page:\n%s", w.kept, body)
	}
	if status, _ := post(t, c, s.server.Link(), "/approvals/password/desk", url.Values{"password": {"right"}}); status != http.StatusNotFound {
		t.Errorf("a password nothing asks for answered %d", status)
	}
}

func TestADashboardWithoutATerminalOnlyListsApprovals(t *testing.T) {
	w := &waiting{}
	s := serveWith(t, w, defaults())
	c := browser(t)
	get(t, c, s.server.Link(), nil)
	_, body := get(t, c, base(t, s.server.Link())+"/approvals/", nil)
	if !strings.Contains(body, "sudo apk add") || strings.Contains(body, "<button") {
		t.Errorf("the page should list the approval without buttons:\n%s", body)
	}
	if status, _ := post(t, c, s.server.Link(), "/approvals/sudo-0123456789ab", url.Values{"answer": {"y"}}); status != http.StatusForbidden {
		t.Errorf("approving answered %d, want %d", status, http.StatusForbidden)
	}
	if len(w.granted) != 0 {
		t.Errorf("granted %v", w.granted)
	}
}
