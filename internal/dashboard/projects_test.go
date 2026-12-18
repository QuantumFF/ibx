package dashboard_test

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/dashboard"
	"github.com/QuantumFF/ibx/internal/secrets"
)

const typedSecret = "s3cr3t-value-77a1"

func (pool) Projects() ([]dashboard.ProjectState, error) { return nil, nil }

func (pool) SaveSettings(string, []byte) (string, error) { return "", nil }

func (pool) SetSecret(string, string, string) (string, error) { return "", nil }

func (pool) DeleteSecret(string, string) (string, error) { return "", nil }

func (pool) Allow(string, string) (string, error) { return "", nil }

func (pool) Withdraw(string, string) (string, error) { return "", nil }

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

type projectsSession struct {
	client *http.Client
	root   string
}

func openProjects(t *testing.T, ops dashboard.Operations) projectsSession {
	t.Helper()
	s, err := dashboard.Listen(ops, defaults())
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = s.Serve() }()
	t.Cleanup(func() { _ = s.Close() })
	c := browser(t)
	if status, body := get(t, c, s.Link(), nil); status != http.StatusOK {
		t.Fatalf("the opening link answered %d\n%s", status, body)
	}
	return projectsSession{client: c, root: base(t, s.Link())}
}

func (s projectsSession) post(t *testing.T, path string, form url.Values) (int, string, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, s.root+path, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", s.root)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Request.URL.String(), string(body)
}

func TestTheProjectsPageShowsSettingsSecretsAndPermissions(t *testing.T) {
	t.Parallel()
	s := openProjects(t, newProjects())
	status, body := get(t, s.client, s.root+"/projects/", nil)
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
	s := openProjects(t, ops)
	status, at, body := s.post(t, "/projects/settings", url.Values{"checkout": {"/home/me/app"}, "settings": {"returned = [\"out\"]\r\nos = \"linux\"\r\n"}})
	if status != http.StatusOK || ops.saved["/home/me/app"] != "returned = [\"out\"]\nos = \"linux\"\n" {
		t.Fatalf("answered %d, saved %q", status, ops.saved)
	}
	if !strings.Contains(body, "Saved /home/me/app/ibx.toml.") || strings.Contains(at, "/projects/settings") {
		t.Errorf("landed on %s, want the Projects page saying what it saved\n%s", at, body)
	}
}

func TestInvalidSettingsAreRefusedAndKeptOnThePage(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	s := openProjects(t, ops)
	status, _, body := s.post(t, "/projects/settings", url.Values{"checkout": {"/home/me/app"}, "settings": {"wrong = 1\n"}})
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
	s := openProjects(t, ops)
	status, _, body := s.post(t, "/projects/secrets/set", url.Values{"project": {"app-0123456789ab"}, "name": {"DB_URL"}, "value": {typedSecret}})
	if status != http.StatusOK || ops.secrets["DB_URL"] != typedSecret || !strings.Contains(body, "Saved the Project Secret DB_URL.") {
		t.Fatalf("answered %d, saved %q\n%s", status, ops.secrets, body)
	}
	_, _, refused := s.post(t, "/projects/secrets/set", url.Values{"project": {"app-0123456789ab"}, "name": {"1BAD"}, "value": {typedSecret}})
	_, api := get(t, s.client, s.root+"/api/projects", nil)
	for name, text := range map[string]string{"the answer": body, "the refusal": refused, "the API": api} {
		if strings.Contains(text, typedSecret) {
			t.Errorf("%s holds the secret's value\n%s", name, text)
		}
	}
	if !strings.Contains(refused, "not a Project Secret name") {
		t.Errorf("the refusal doesn't name the problem\n%s", refused)
	}
	status, _, body = s.post(t, "/projects/secrets/delete", url.Values{"project": {"app-0123456789ab"}, "name": {"DB_URL"}})
	if _, still := ops.secrets["DB_URL"]; status != http.StatusOK || still || !strings.Contains(body, "Deleted the Project Secret DB_URL.") {
		t.Errorf("answered %d, secrets %q\n%s", status, ops.secrets, body)
	}
}

func TestAPermissionIsGivenAndWithdrawn(t *testing.T) {
	t.Parallel()
	ops := newProjects()
	s := openProjects(t, ops)
	form := url.Values{"project": {"app-0123456789ab"}, "machine": {"desk"}}
	status, _, body := s.post(t, "/projects/permissions/allow", form)
	if status != http.StatusOK || !ops.allowed["desk"] || !strings.Contains(body, "Withdraw") {
		t.Fatalf("answered %d, allowed %v\n%s", status, ops.allowed, body)
	}
	status, _, body = s.post(t, "/projects/permissions/withdraw", form)
	if status != http.StatusOK || ops.allowed["desk"] || !strings.Contains(body, "deleted .env from desk") {
		t.Errorf("answered %d, allowed %v\n%s", status, ops.allowed, body)
	}
}
