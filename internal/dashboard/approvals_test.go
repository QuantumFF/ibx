package dashboard_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/dashboard"
	"github.com/QuantumFF/ibx/internal/dashboard/api"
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

func approvals(t *testing.T, s session) api.Approvals {
	t.Helper()
	status, body := s.get(t, "/api/approvals")
	var a api.Approvals
	if err := json.Unmarshal([]byte(body), &a); status != http.StatusOK || err != nil {
		t.Fatalf("/api/approvals answered %d %q: %v", status, body, err)
	}
	return a
}

func TestTheApprovalsAPIGivesTheExactTextAndEveryAnswer(t *testing.T) {
	s := open(t, &waiting{}, fromTerminal())
	a := approvals(t, s)
	if len(a.Requests) != 1 || len(a.Passwords) != 0 {
		t.Fatalf("/api/approvals gave %+v, want one request and no password asked", a)
	}
	r := a.Requests[0]
	if r.ID != "sudo-0123456789ab" || r.Summary != "a sudo command in the Setup Script, to run on desk" || r.Detail != "sudo apk add <nodejs> && echo \"done\"\n" {
		t.Errorf("the request is %+v, want the exact text", r)
	}
	want := []api.Choice{{Answer: "y", Label: "Approve"}, {Answer: "a", Label: "Approve on every Machine, later ones included"}}
	if !slices.Equal(r.Choices, want) {
		t.Errorf("the choices are %+v, want %+v", r.Choices, want)
	}
}

func TestNothingWaitingIsAnEmptyList(t *testing.T) {
	s := open(t, pool{}, fromTerminal())
	if status, body := s.get(t, "/api/approvals"); status != http.StatusOK || strings.TrimSpace(body) != `{"passwords":[],"requests":[]}` {
		t.Errorf("/api/approvals answered %d %q, want empty lists", status, body)
	}
}

func TestApprovingGrantsTheChosenAnswerAndSaysWhat(t *testing.T) {
	w := &waiting{}
	s := open(t, w, fromTerminal())
	status, body := s.act(t, "/api/approvals/approve", api.Approve{ID: "sudo-0123456789ab", Answer: "a"})
	if status != http.StatusOK || strings.TrimSpace(body) != `{"notice":"Approved: a sudo command in the Setup Script, to run on desk."}` {
		t.Errorf("approving answered %d %q", status, body)
	}
	if len(w.granted) != 1 || w.granted[0] != "a" {
		t.Errorf("granted %v, want every Machine", w.granted)
	}
	if a := approvals(t, s); len(a.Requests) != 0 {
		t.Errorf("after approving the API still gives %+v", a.Requests)
	}
}

func TestApprovingWhatDoesNotWaitSaysWhy(t *testing.T) {
	w := &waiting{}
	s := open(t, w, fromTerminal())
	status, body := s.act(t, "/api/approvals/approve", api.Approve{ID: "sudo-0123456789ab", Answer: "n"})
	if status != http.StatusConflict || !strings.Contains(body, "not one of the answers") {
		t.Errorf("approving with an answer it doesn't offer answered %d %q", status, body)
	}
	if len(w.granted) != 0 {
		t.Errorf("granted %v", w.granted)
	}
}

func askedForThePassword(t *testing.T, w *waiting) session {
	t.Helper()
	w.needs = true
	s := open(t, w, fromTerminal())
	status, body := s.act(t, "/api/approvals/approve", api.Approve{ID: "sudo-0123456789ab", Answer: "y"})
	if status != http.StatusOK || !strings.Contains(body, "Type the sudo password below.") {
		t.Fatalf("approving answered %d %q, want it to ask for the password", status, body)
	}
	if a := approvals(t, s); len(a.Passwords) != 1 || a.Passwords[0] != (api.PasswordStep{Machine: "desk", Intro: "ibx saves it in your keyring unless you say no."}) {
		t.Fatalf("after approving the API asks for %+v, want the password on desk", a.Passwords)
	}
	return s
}

func TestAWrongSudoPasswordAsksAgain(t *testing.T) {
	w := &waiting{}
	s := askedForThePassword(t, w)
	status, body := s.act(t, "/api/approvals/password", api.SudoPassword{Machine: "desk", Password: "wrong", Save: true})
	if status != http.StatusConflict || strings.TrimSpace(body) != "That password didn't work for sudo on desk." {
		t.Errorf("a wrong password answered %d %q", status, body)
	}
	if a := approvals(t, s); len(a.Passwords) != 1 {
		t.Errorf("after a wrong password the API asks for %+v, want the password again", a.Passwords)
	}
	if len(w.kept) != 0 {
		t.Errorf("kept %v", w.kept)
	}
}

func TestTheSudoPasswordIsSavedOnlyWhenAsked(t *testing.T) {
	for save, want := range map[bool]string{true: "desk right saved", false: "desk right not saved"} {
		w := &waiting{}
		s := askedForThePassword(t, w)
		status, body := s.act(t, "/api/approvals/password", api.SudoPassword{Machine: "desk", Password: "right", Save: save})
		if status != http.StatusOK || strings.TrimSpace(body) != `{"notice":"Saved in your keyring."}` {
			t.Errorf("the right password answered %d %q", status, body)
		}
		if !slices.Equal(w.kept, []string{want}) {
			t.Errorf("with save %v kept %v, want %q", save, w.kept, want)
		}
		if a := approvals(t, s); len(a.Passwords) != 0 {
			t.Errorf("after the password the API still asks for %+v", a.Passwords)
		}
		if status, _ := s.act(t, "/api/approvals/password", api.SudoPassword{Machine: "desk", Password: "right"}); status != http.StatusConflict {
			t.Errorf("a password nothing asks for answered %d", status)
		}
	}
}

func TestNotNowSavesNoSudoPassword(t *testing.T) {
	w := &waiting{}
	s := askedForThePassword(t, w)
	status, body := s.act(t, "/api/approvals/password/skip", api.NoSudoPassword{Machine: "desk"})
	if status != http.StatusOK || !strings.Contains(body, "ibx sudo password desk") {
		t.Errorf("Not now answered %d %q", status, body)
	}
	if a := approvals(t, s); len(a.Passwords) != 0 || len(w.kept) != 0 {
		t.Errorf("after Not now the API asks for %+v and kept %v", a.Passwords, w.kept)
	}
}

func TestTheSudoPasswordIsNeverInTheLiveData(t *testing.T) {
	w := &waiting{}
	s := askedForThePassword(t, w)
	events := s.stream(t, "/events?api=/api/approvals")
	next(t, events)
	s.act(t, "/api/approvals/password", api.SudoPassword{Machine: "desk", Password: "wrong", Save: true})
	s.act(t, "/api/approvals/password", api.SudoPassword{Machine: "desk", Password: "right", Save: true})
	if e := next(t, events); e.name != "data" || strings.Contains(e.data, "right") || strings.Contains(e.data, "wrong") {
		t.Errorf("the stream sent %+v, want the change without the password", e)
	}
}

func TestTheAPISaysWhetherATerminalStartedTheDashboard(t *testing.T) {
	for o, want := range map[*dashboard.Options]string{ptr(defaults()): `{"terminal":false}`, ptr(fromTerminal()): `{"terminal":true}`} {
		s := open(t, pool{}, *o)
		if status, body := s.get(t, "/api/dashboard"); status != http.StatusOK || strings.TrimSpace(body) != want {
			t.Errorf("/api/dashboard answered %d %q, want %s", status, body, want)
		}
	}
}

func ptr[T any](v T) *T {
	return &v
}

func TestADashboardWithoutATerminalOnlyListsApprovals(t *testing.T) {
	w := &waiting{needs: true}
	s := open(t, w, defaults())
	if a := approvals(t, s); len(a.Requests) != 1 {
		t.Errorf("without a terminal the API gives %+v, want the approval listed", a.Requests)
	}
	for path, request := range map[string]any{
		"/api/approvals/approve":       api.Approve{ID: "sudo-0123456789ab", Answer: "y"},
		"/api/approvals/password":      api.SudoPassword{Machine: "desk", Password: "right", Save: true},
		"/api/approvals/password/skip": api.NoSudoPassword{Machine: "desk"},
	} {
		status, body := s.act(t, path, request)
		if status != http.StatusForbidden || !strings.Contains(body, "started without an interactive terminal") || !strings.Contains(body, "ibx approve NAME") {
			t.Errorf("%s answered %d %q, want %d and how to approve", path, status, body, http.StatusForbidden)
		}
	}
	if len(w.granted) != 0 || len(w.kept) != 0 {
		t.Errorf("granted %v and kept %v", w.granted, w.kept)
	}
}

func TestTheOldApprovalFormsAreGone(t *testing.T) {
	s := open(t, &waiting{}, fromTerminal())
	for _, path := range []string{"/approvals/sudo-0123456789ab", "/approvals/password/desk"} {
		if status, _ := s.post(t, path, url.Values{"answer": {"y"}}); status != http.StatusNotFound && status != http.StatusMethodNotAllowed {
			t.Errorf("the old form %s answered %d", path, status)
		}
	}
}
