package dashboard_test

import (
	"errors"
	"net/http"
	"net/url"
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

func TestTheProjectsPageShowsSettingsSecretsAndPermissions(t *testing.T) {
	t.Parallel()
	s := open(t, newProjects(), fromTerminal())
	status, body := s.get(t, "/projects")
	if status != http.StatusOK {
		t.Fatalf("answered %d\n%s", status, body)
	}
	for _, want := range []string{"app-0123456789ab", "/home/me/app", "returned = [&#34;reports&#34;]", "saved by ibx on this Sender", ".env", "DB_URL", "pnpm test", "desk", "Allow"} {
		if !strings.Contains(body, want) {
			t.Errorf("the page doesn't say %q\n%s", want, body)
		}
	}
}

func TestSettingsEditedOnThePageAreSaved(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	s := open(t, ops, defaults())
	status, to := s.redirect(t, "/projects/settings", url.Values{"checkout": {"/home/me/app"}, "settings": {"returned = [\"out\"]\r\nos = \"linux\"\r\n"}})
	if status != http.StatusSeeOther || ops.saved["/home/me/app"] != "returned = [\"out\"]\nos = \"linux\"\n" {
		t.Fatalf("answered %d, saved %q", status, ops.saved)
	}
	if body := s.page(t, to); !strings.HasPrefix(to, "/projects?") || !strings.Contains(body, "Saved /home/me/app/ibx.toml.") {
		t.Errorf("went to %s, want the Projects page saying what it saved\n%s", to, body)
	}
}

func TestInvalidSettingsAreRefusedAndKeptOnThePage(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	s := open(t, ops, defaults())
	status, body := s.post(t, "/projects/settings", url.Values{"checkout": {"/home/me/app"}, "settings": {"wrong = 1\n"}})
	if status != http.StatusUnprocessableEntity || len(ops.saved) != 0 {
		t.Fatalf("answered %d and saved %q, want %d and nothing saved", status, ops.saved, http.StatusUnprocessableEntity)
	}
	for _, want := range []string{"line 1: unknown setting wrong", "wrong = 1", `role="alert"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the page doesn't say %q\n%s", want, body)
		}
	}
}

func TestAProjectSecretIsSetAndDeletedButNeverShown(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	s := open(t, ops, fromTerminal())
	status, body := s.post(t, "/projects/secrets/set", url.Values{"project": {"app-0123456789ab"}, "name": {"DB_URL"}, "value": {typedSecret}})
	if status != http.StatusOK || ops.secrets["DB_URL"] != typedSecret || !strings.Contains(body, "Saved the Project Secret DB_URL.") {
		t.Fatalf("answered %d, saved %q\n%s", status, ops.secrets, body)
	}
	_, refused := s.post(t, "/projects/secrets/set", url.Values{"project": {"app-0123456789ab"}, "name": {"1BAD"}, "value": {typedSecret}})
	_, api := s.get(t, "/api/projects")
	for name, text := range map[string]string{"the answer": body, "the refusal": refused, "the API": api} {
		if strings.Contains(text, typedSecret) {
			t.Errorf("%s holds the secret's value\n%s", name, text)
		}
	}
	if !strings.Contains(refused, "not a Project Secret name") {
		t.Errorf("the refusal doesn't name the problem\n%s", refused)
	}
	status, body = s.post(t, "/projects/secrets/delete", url.Values{"project": {"app-0123456789ab"}, "name": {"DB_URL"}})
	if _, still := ops.secrets["DB_URL"]; status != http.StatusOK || still || !strings.Contains(body, "Deleted the Project Secret DB_URL.") {
		t.Errorf("answered %d, secrets %q\n%s", status, ops.secrets, body)
	}
}

func TestAPermissionIsGivenAndWithdrawn(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	s := open(t, ops, fromTerminal())
	form := url.Values{"project": {"app-0123456789ab"}, "machine": {"desk"}}
	status, body := s.post(t, "/projects/permissions/allow", form)
	if status != http.StatusOK || !ops.allowed["desk"] || !strings.Contains(body, "Withdraw") {
		t.Fatalf("answered %d, allowed %v\n%s", status, ops.allowed, body)
	}
	status, body = s.post(t, "/projects/permissions/withdraw", form)
	if status != http.StatusOK || ops.allowed["desk"] || !strings.Contains(body, "deleted .env from desk") {
		t.Errorf("answered %d, allowed %v\n%s", status, ops.allowed, body)
	}
}

func TestADashboardWithoutATerminalGivesNoPermissionAndSavesNoProjectSecret(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	s := open(t, ops, defaults())
	_, body := s.get(t, "/projects")
	if strings.Contains(body, ">Allow<") || strings.Contains(body, `action="/projects/secrets/set"`) {
		t.Errorf("the page offers an Allow button or the Project Secret form\n%s", body)
	}
	if status, body := s.post(t, "/projects/permissions/allow", url.Values{"project": {"app-0123456789ab"}, "machine": {"desk"}}); status != http.StatusForbidden || !strings.Contains(body, "interactive terminal") {
		t.Errorf("allowing answered %d\n%s", status, body)
	}
	if status, _ := s.post(t, "/projects/secrets/set", url.Values{"project": {"app-0123456789ab"}, "name": {"DB_URL"}, "value": {typedSecret}}); status != http.StatusForbidden {
		t.Errorf("saving a Project Secret answered %d, want %d", status, http.StatusForbidden)
	}
	if len(ops.allowed) != 0 || len(ops.secrets) != 0 {
		t.Errorf("allowed %v and saved %v, want nothing", ops.allowed, ops.secrets)
	}
}
