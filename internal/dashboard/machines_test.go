package dashboard_test

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/dashboard"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/machine"
)

func (pool) MachineSettings() ([]machine.Configured, error) { return nil, nil }

func (pool) ChangeMachine(string, ...helper.SettingChange) (helper.Settings, error) {
	return helper.Settings{}, nil
}

func (pool) SuggestMachines() (machine.Suggestions, error) { return machine.Suggestions{}, nil }

func (pool) CheckMachine(name string) (machine.Report, error) { return machine.Report{Name: name}, nil }

func (pool) AddMachine(machine.Report) (machine.TestResult, error) { return machine.TestResult{}, nil }

func (pool) DeclineMachine(machine.Report) {}

func (pool) RemoveMachine(string, bool) error { return nil }

type managed struct {
	pool
	mu       sync.Mutex
	settings map[string]helper.Settings
	offline  map[string]string
	changes  []helper.SettingChange
	problems []string
	added    []string
	declined []string
	removed  []string
}

func newManaged() *managed {
	return &managed{
		settings: map[string]helper.Settings{"desk": {UnattendedLimit: 5 * time.Minute, OnlyWhenPluggedIn: true, OnlyWhenOthersAreFull: helper.Never, LowPriority: helper.Never}},
		offline:  map[string]string{"laptop": "the Machine laptop is offline, and its settings live on it"},
	}
}

func (m *managed) MachineSettings() ([]machine.Configured, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []machine.Configured
	for name, s := range m.settings {
		out = append(out, machine.Configured{Name: name, Settings: s})
	}
	for name, reason := range m.offline {
		out = append(out, machine.Configured{Name: name, Unchangeable: reason})
	}
	slices.SortFunc(out, func(a, b machine.Configured) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (m *managed) ChangeMachine(name string, changes ...helper.SettingChange) (helper.Settings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if reason, ok := m.offline[name]; ok {
		return helper.Settings{}, errors.New(reason)
	}
	m.changes = append(m.changes, changes...)
	s := m.settings[name]
	for _, c := range changes {
		if c.Name == "paused" {
			s.Paused = c.Value == "true"
		}
	}
	m.settings[name] = s
	return s, nil
}

func (m *managed) SuggestMachines() (machine.Suggestions, error) {
	return machine.Suggestions{Machines: []machine.Suggestion{{Name: "attic", From: []string{machine.FromSSHConfig}}}}, nil
}

func (m *managed) CheckMachine(name string) (machine.Report, error) {
	return machine.Report{Name: name, System: "Linux x86_64", Tools: []machine.Tool{{Name: "bash", Found: true}}, Problems: m.problems}, nil
}

func (m *managed) AddMachine(r machine.Report) (machine.TestResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.added = append(m.added, r.Name)
	m.settings[r.Name] = helper.Settings{UnattendedLimit: time.Minute}
	return machine.TestResult{Command: "ibx version", Output: "ibx 1.2.3"}, nil
}

func (m *managed) DeclineMachine(r machine.Report) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.declined = append(m.declined, r.Name)
}

func (m *managed) RemoveMachine(name string, forget bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	how := "remove"
	if forget {
		how = "forget"
	}
	m.removed = append(m.removed, how+" "+name)
	delete(m.settings, name)
	delete(m.offline, name)
	return nil
}

type session struct {
	client *http.Client
	root   string
}

func openManaged(t *testing.T, ops dashboard.Operations) session {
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
	return session{client: c, root: base(t, s.Link())}
}

func (s session) page(t *testing.T) string {
	t.Helper()
	status, body := get(t, s.client, s.root+"/machines", nil)
	if status != http.StatusOK {
		t.Fatalf("the Machines page answered %d\n%s", status, body)
	}
	return body
}

func (s session) post(t *testing.T, form url.Values) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, s.root+"/machines", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", s.root)
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body strings.Builder
	_, _ = io.Copy(&body, resp.Body)
	return resp.StatusCode, body.String()
}

func TestTheMachinesPageShowsEverySetting(t *testing.T) {
	body := openManaged(t, newManaged()).page(t)
	for _, name := range helper.SettingNames() {
		if !strings.Contains(body, `name="setting.`+name+`"`) {
			t.Errorf("the page has no field for %s\n%s", name, body)
		}
	}
	if !strings.Contains(body, `value="5m0s"`) {
		t.Errorf("the page doesn't show desk's unattended_limit of 5m0s\n%s", body)
	}
}

func TestAnOfflineMachinesSettingsCantBeChanged(t *testing.T) {
	body := openManaged(t, newManaged()).page(t)
	start := strings.Index(body, `data-machine="laptop"`)
	if start < 0 {
		t.Fatalf("the page doesn't show laptop\n%s", body)
	}
	card := body[start:]
	if end := strings.Index(card, "</li>"); end >= 0 {
		card = card[:end]
	}
	if !strings.Contains(card, "laptop is offline, and its settings live on it") {
		t.Errorf("laptop's card doesn't give the reason\n%s", card)
	}
	if strings.Contains(card, "setting.") || strings.Contains(card, `value="pause"`) {
		t.Errorf("laptop's card lets the person change a setting\n%s", card)
	}
}

func TestOnlyChangedSettingsAreSent(t *testing.T) {
	ops := newManaged()
	s := openManaged(t, ops)
	form := url.Values{"action": {"settings"}, "machine": {"desk"}}
	for _, v := range ops.settings["desk"].Values() {
		form.Set("was."+v.Name, v.Value)
		form.Set("setting."+v.Name, v.Value)
	}
	form.Set("setting.run_limit", "3")
	status, body := s.post(t, form)
	if status != http.StatusOK || !strings.Contains(body, "Saved the settings of desk") {
		t.Errorf("saving answered %d\n%s", status, body)
	}
	want := []helper.SettingChange{{Name: "run_limit", Value: "3"}}
	if !slices.Equal(ops.changes, want) {
		t.Errorf("the dashboard sent %+v, want %+v", ops.changes, want)
	}
}

func TestPauseAndResumeChangeTheSetting(t *testing.T) {
	ops := newManaged()
	s := openManaged(t, ops)
	if status, body := s.post(t, url.Values{"action": {"pause"}, "machine": {"desk"}}); status != http.StatusOK || !strings.Contains(body, "Paused desk") {
		t.Errorf("pausing answered %d\n%s", status, body)
	}
	if !ops.settings["desk"].Paused {
		t.Error("desk isn't Paused")
	}
	if status, body := s.post(t, url.Values{"action": {"resume"}, "machine": {"desk"}}); status != http.StatusOK || !strings.Contains(body, "Resumed desk") {
		t.Errorf("resuming answered %d\n%s", status, body)
	}
	if ops.settings["desk"].Paused {
		t.Error("desk is still Paused")
	}
}

func TestChangingAnOfflineMachineSaysWhy(t *testing.T) {
	s := openManaged(t, newManaged())
	status, body := s.post(t, url.Values{"action": {"pause"}, "machine": {"laptop"}})
	if status != http.StatusUnprocessableEntity || !strings.Contains(body, "laptop is offline") {
		t.Errorf("pausing an offline Machine answered %d\n%s", status, body)
	}
}

func TestAddingAMachineWaitsForApproval(t *testing.T) {
	ops := newManaged()
	s := openManaged(t, ops)
	if !strings.Contains(s.page(t), "attic") {
		t.Error("the page doesn't suggest attic")
	}
	status, body := s.post(t, url.Values{"action": {"check"}, "machine": {"attic"}})
	if status != http.StatusOK || !strings.Contains(body, "Connected to attic over SSH: Linux x86_64") || !strings.Contains(body, "ibx will install") {
		t.Fatalf("checking attic answered %d\n%s", status, body)
	}
	if len(ops.added) != 0 {
		t.Fatalf("the dashboard added %v before the person approved", ops.added)
	}
	status, body = s.post(t, url.Values{"action": {"add"}, "machine": {"attic"}})
	if status != http.StatusOK || !strings.Contains(body, "Added attic to the Pool") || !strings.Contains(body, "ibx 1.2.3") {
		t.Errorf("approving attic answered %d\n%s", status, body)
	}
	if !slices.Equal(ops.added, []string{"attic"}) {
		t.Errorf("the dashboard added %v, want attic", ops.added)
	}
	if status, _ := s.post(t, url.Values{"action": {"add"}, "machine": {"attic"}}); status != http.StatusUnprocessableEntity {
		t.Errorf("approving attic a second time answered %d", status)
	}
}

func TestDecliningAMachineInstallsNothing(t *testing.T) {
	ops := newManaged()
	s := openManaged(t, ops)
	s.post(t, url.Values{"action": {"check"}, "machine": {"attic"}})
	status, body := s.post(t, url.Values{"action": {"decline"}, "machine": {"attic"}})
	if status != http.StatusOK || !strings.Contains(body, "Nothing installed") {
		t.Errorf("declining answered %d\n%s", status, body)
	}
	if len(ops.added) != 0 || !slices.Equal(ops.declined, []string{"attic"}) {
		t.Errorf("added %v and declined %v, want only attic declined", ops.added, ops.declined)
	}
}

func TestAMachineWithProblemsCantBeApproved(t *testing.T) {
	ops := newManaged()
	ops.problems = []string{"rsync is missing on attic"}
	s := openManaged(t, ops)
	status, body := s.post(t, url.Values{"action": {"check"}, "machine": {"attic"}})
	if status != http.StatusUnprocessableEntity || !strings.Contains(body, "rsync is missing on attic") || strings.Contains(body, `value="add"`) {
		t.Errorf("checking attic answered %d\n%s", status, body)
	}
	if !slices.Equal(ops.declined, []string{"attic"}) {
		t.Errorf("declined %v, want attic", ops.declined)
	}
}

func TestRemovingAMachineAsksFirst(t *testing.T) {
	ops := newManaged()
	s := openManaged(t, ops)
	status, body := s.post(t, url.Values{"action": {"remove"}, "machine": {"desk"}})
	if status != http.StatusOK || !strings.Contains(body, "Remove desk") || len(ops.removed) != 0 {
		t.Fatalf("asking to remove desk answered %d and removed %v\n%s", status, ops.removed, body)
	}
	status, body = s.post(t, url.Values{"action": {"remove"}, "machine": {"desk"}, "confirmed": {"yes"}})
	if status != http.StatusOK || !strings.Contains(body, "Removed desk") {
		t.Errorf("removing desk answered %d\n%s", status, body)
	}
	s.post(t, url.Values{"action": {"forget"}, "machine": {"laptop"}, "confirmed": {"yes"}})
	if want := []string{"remove desk", "forget laptop"}; !slices.Equal(ops.removed, want) {
		t.Errorf("removed %v, want %v", ops.removed, want)
	}
}
