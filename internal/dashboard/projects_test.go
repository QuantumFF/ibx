package dashboard_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/dashboard"
	"github.com/QuantumFF/ibx/internal/secrets"
)

const typedSecret = "s3cr3t-value-77a1"

type projects struct {
	pool
	saved    map[string]string
	secrets  map[string]string
	allowed  map[string]bool
	settings string
}

func newProjects() *projects {
	return &projects{saved: map[string]string{}, secrets: map[string]string{}, allowed: map[string]bool{}, settings: "returned = [\"reports\"]\n"}
}

func (p *projects) Projects() ([]dashboard.ProjectState, error) {
	_, saved := p.secrets["DB_URL"]
	return []dashboard.ProjectState{{
		ID:        "app-0123456789ab",
		Checkouts: []dashboard.CheckoutState{{Root: "/home/me/app", Settings: p.settings, Exists: true, Trust: "/home/me/app/ibx.toml was saved by ibx on this Sender", Withheld: []string{".env"}}},
		Secrets:   []secrets.Listed{{Name: "DB_URL", Commands: []string{"pnpm test"}, Saved: saved}},
		Machines:  []dashboard.MachinePermission{{Machine: "desk", Allowed: p.allowed["desk"], Given: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}},
	}}, nil
}

func (p *projects) SaveSettings(checkout string, content []byte) (string, error) {
	if strings.Contains(string(content), "wrong") {
		return "", errors.New("line 1: unknown setting wrong")
	}
	p.saved[checkout] = string(content)
	p.settings = string(content)
	return "Saved " + checkout + "/ibx.toml.", nil
}

func (p *projects) SetSecret(project, name, value string) (string, error) {
	if name == "1BAD" {
		return "", errors.New(`"1BAD" is not a Project Secret name`)
	}
	p.secrets[name] = value
	return "Saved the Project Secret " + name + ".", nil
}

func (p *projects) DeleteSecret(project, name string) (string, error) {
	delete(p.secrets, name)
	return "Deleted the Project Secret " + name + ".", nil
}

func (p *projects) Allow(project, machine string) (string, error) {
	p.allowed[machine] = true
	return "Allowed the Project " + project + " on the Machine " + machine + ".", nil
}

func (p *projects) Withdraw(project, machine string) (string, error) {
	p.allowed[machine] = false
	return "Withdrew the permission and deleted .env from " + machine + ".", nil
}

func TestTheProjectsAPIGivesSettingsSecretsAndPermissions(t *testing.T) {
	t.Parallel()
	s := open(t, newProjects(), fromTerminal())
	status, body := s.get(t, "/api/projects")
	var got []struct {
		ID        string `json:"id"`
		Checkouts []struct {
			Root     string   `json:"root"`
			Settings string   `json:"settings"`
			Exists   bool     `json:"exists"`
			Trust    string   `json:"trust"`
			Withheld []string `json:"withheld"`
		} `json:"checkouts"`
		Secrets []struct {
			Name     string   `json:"name"`
			Commands []string `json:"commands"`
			Saved    bool     `json:"saved"`
		} `json:"secrets"`
		Machines []struct {
			Machine string `json:"machine"`
			Allowed bool   `json:"allowed"`
		} `json:"machines"`
	}
	if err := json.Unmarshal([]byte(body), &got); status != http.StatusOK || err != nil || len(got) != 1 {
		t.Fatalf("/api/projects answered %d %q: %v", status, body, err)
	}
	p := got[0]
	if p.ID != "app-0123456789ab" || len(p.Checkouts) != 1 || len(p.Secrets) != 1 || len(p.Machines) != 1 {
		t.Fatalf("/api/projects gave %+v", p)
	}
	c := p.Checkouts[0]
	if c.Root != "/home/me/app" || c.Settings != "returned = [\"reports\"]\n" || !c.Exists || !strings.Contains(c.Trust, "saved by ibx on this Sender") || !slices.Equal(c.Withheld, []string{".env"}) {
		t.Errorf("the Checkout is %+v", c)
	}
	if secret := p.Secrets[0]; secret.Name != "DB_URL" || !slices.Equal(secret.Commands, []string{"pnpm test"}) || secret.Saved {
		t.Errorf("the Project Secret is %+v", secret)
	}
	if m := p.Machines[0]; m.Machine != "desk" || m.Allowed {
		t.Errorf("the permission is %+v", m)
	}
}

func TestTheProjectsPageIsInTheApp(t *testing.T) {
	t.Parallel()
	s := open(t, newProjects(), fromTerminal())
	if shell, body := s.page(t, "/queue"), s.page(t, "/projects"); body != shell {
		t.Errorf("/projects isn't the app's shell\n%s", body)
	}
}

func TestSettingsEditedOnThePageAreSaved(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	s := open(t, ops, defaults())
	status, body := s.act(t, "/api/projects/settings", map[string]string{"checkout": "/home/me/app", "settings": "returned = [\"out\"]\r\nos = \"linux\"\r\n"})
	if status != http.StatusOK || ops.saved["/home/me/app"] != "returned = [\"out\"]\nos = \"linux\"\n" {
		t.Fatalf("answered %d %q, saved %q", status, body, ops.saved)
	}
	if strings.TrimSpace(body) != `{"notice":"Saved /home/me/app/ibx.toml."}` {
		t.Errorf("answered %q, want the status line's text", body)
	}
}

func TestLongSettingsAreSaved(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	s := open(t, ops, defaults())
	long := "returned = [\"" + strings.Repeat("a", 512<<10) + "\"]\n"
	if status, body := s.act(t, "/api/projects/settings", map[string]string{"checkout": "/home/me/app", "settings": long}); status != http.StatusOK || ops.saved["/home/me/app"] != long {
		t.Errorf("saving 512 KiB of settings answered %d %q", status, body)
	}
}

func TestInvalidSettingsAreRefusedWithTheReason(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	s := open(t, ops, defaults())
	status, body := s.act(t, "/api/projects/settings", map[string]string{"checkout": "/home/me/app", "settings": "wrong = 1\n"})
	if status != http.StatusConflict || len(ops.saved) != 0 || strings.TrimSpace(body) != "line 1: unknown setting wrong" {
		t.Errorf("answered %d %q and saved %q, want %d, the reason and nothing saved", status, body, ops.saved, http.StatusConflict)
	}
}

func TestAProjectSecretIsSetAndDeletedButNeverShown(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	s := open(t, ops, fromTerminal())
	status, body := s.act(t, "/api/projects/secrets/set", map[string]string{"project": "app-0123456789ab", "name": "DB_URL", "value": typedSecret})
	if status != http.StatusOK || ops.secrets["DB_URL"] != typedSecret || strings.TrimSpace(body) != `{"notice":"Saved the Project Secret DB_URL."}` {
		t.Fatalf("answered %d %q, saved %q", status, body, ops.secrets)
	}
	refusedStatus, refused := s.act(t, "/api/projects/secrets/set", map[string]string{"project": "app-0123456789ab", "name": "1BAD", "value": typedSecret})
	_, unreadable := s.act(t, "/api/projects/secrets/set", map[string]any{"project": "app-0123456789ab", "name": "DB_URL", "value": typedSecret, "other": typedSecret})
	_, api := s.get(t, "/api/projects")
	for name, text := range map[string]string{"the answer": body, "the refusal": refused, "the unreadable request's answer": unreadable, "the API": api} {
		if strings.Contains(text, typedSecret) {
			t.Errorf("%s holds the secret's value\n%s", name, text)
		}
	}
	if refusedStatus != http.StatusConflict || !strings.Contains(refused, "not a Project Secret name") {
		t.Errorf("the refusal answered %d %q, want %d naming the problem", refusedStatus, refused, http.StatusConflict)
	}
	status, body = s.act(t, "/api/projects/secrets/delete", map[string]string{"project": "app-0123456789ab", "name": "DB_URL"})
	if _, still := ops.secrets["DB_URL"]; status != http.StatusOK || still || strings.TrimSpace(body) != `{"notice":"Deleted the Project Secret DB_URL."}` {
		t.Errorf("deleting answered %d %q, secrets %q", status, body, ops.secrets)
	}
}

func TestAPermissionIsGivenAndWithdrawn(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	s := open(t, ops, fromTerminal())
	request := map[string]string{"project": "app-0123456789ab", "machine": "desk"}
	status, body := s.act(t, "/api/projects/permissions/allow", request)
	if status != http.StatusOK || !ops.allowed["desk"] || strings.TrimSpace(body) != `{"notice":"Allowed the Project app-0123456789ab on the Machine desk."}` {
		t.Fatalf("allowing answered %d %q, allowed %v", status, body, ops.allowed)
	}
	status, body = s.act(t, "/api/projects/permissions/withdraw", request)
	if status != http.StatusOK || ops.allowed["desk"] || !strings.Contains(body, "deleted .env from desk") {
		t.Errorf("withdrawing answered %d %q, allowed %v", status, body, ops.allowed)
	}
}

func TestADashboardWithoutATerminalGivesNoPermissionAndSavesNoProjectSecret(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	ops.allowed["desk"] = true
	ops.secrets["DB_URL"] = "kept"
	s := open(t, ops, defaults())
	if status, body := s.act(t, "/api/projects/permissions/allow", map[string]string{"project": "app-0123456789ab", "machine": "tower"}); status != http.StatusForbidden || !strings.Contains(body, "ibx permission allow MACHINE") {
		t.Errorf("allowing answered %d %q", status, body)
	}
	if status, body := s.act(t, "/api/projects/secrets/set", map[string]string{"project": "app-0123456789ab", "name": "API_KEY", "value": typedSecret}); status != http.StatusForbidden || !strings.Contains(body, "ibx secret set NAME") || strings.Contains(body, typedSecret) {
		t.Errorf("saving a Project Secret answered %d %q", status, body)
	}
	if ops.allowed["tower"] || ops.secrets["API_KEY"] != "" {
		t.Errorf("allowed %v and saved %v, want nothing new", ops.allowed, ops.secrets)
	}
	if status, _ := s.act(t, "/api/projects/permissions/withdraw", map[string]string{"project": "app-0123456789ab", "machine": "desk"}); status != http.StatusOK || ops.allowed["desk"] {
		t.Errorf("withdrawing without a terminal answered %d, allowed %v", status, ops.allowed)
	}
	if status, _ := s.act(t, "/api/projects/secrets/delete", map[string]string{"project": "app-0123456789ab", "name": "DB_URL"}); status != http.StatusOK {
		t.Errorf("deleting a Project Secret without a terminal answered %d", status)
	}
	if _, still := ops.secrets["DB_URL"]; still {
		t.Error("the Project Secret is still saved after deleting it without a terminal")
	}
}

func TestTheOldProjectFormsAreGone(t *testing.T) {
	t.Parallel()
	s := open(t, newProjects(), fromTerminal())
	for _, path := range []string{"/projects/settings", "/projects/secrets/set", "/projects/secrets/delete", "/projects/permissions/allow", "/projects/permissions/withdraw"} {
		if status, _ := s.post(t, path, url.Values{"project": {"app-0123456789ab"}}); status != http.StatusNotFound && status != http.StatusMethodNotAllowed {
			t.Errorf("the old form %s answered %d", path, status)
		}
	}
}
