package dashboard_test

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/machine"
)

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

func TestTheMachinesPageShowsEverySetting(t *testing.T) {
	body := open(t, newManaged(), defaults()).page(t, "/machines")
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
	body := open(t, newManaged(), defaults()).page(t, "/machines")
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
	s := open(t, ops, defaults())
	form := url.Values{"action": {"settings"}, "machine": {"desk"}}
	for _, v := range ops.settings["desk"].Values() {
		form.Set("was."+v.Name, v.Value)
		form.Set("setting."+v.Name, v.Value)
	}
	form.Set("setting.run_limit", "3")
	status, body := s.post(t, "/machines", form)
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
	s := open(t, ops, defaults())
	if status, body := s.post(t, "/machines", url.Values{"action": {"pause"}, "machine": {"desk"}}); status != http.StatusOK || !strings.Contains(body, "Paused desk") {
		t.Errorf("pausing answered %d\n%s", status, body)
	}
	if !ops.settings["desk"].Paused {
		t.Error("desk isn't Paused")
	}
	if status, body := s.post(t, "/machines", url.Values{"action": {"resume"}, "machine": {"desk"}}); status != http.StatusOK || !strings.Contains(body, "Resumed desk") {
		t.Errorf("resuming answered %d\n%s", status, body)
	}
	if ops.settings["desk"].Paused {
		t.Error("desk is still Paused")
	}
}

func TestChangingAnOfflineMachineSaysWhy(t *testing.T) {
	s := open(t, newManaged(), defaults())
	status, body := s.post(t, "/machines", url.Values{"action": {"pause"}, "machine": {"laptop"}})
	if status != http.StatusUnprocessableEntity || !strings.Contains(body, "laptop is offline") {
		t.Errorf("pausing an offline Machine answered %d\n%s", status, body)
	}
}

func TestAddingAMachineWaitsForApproval(t *testing.T) {
	ops := newManaged()
	s := open(t, ops, fromTerminal())
	if !strings.Contains(s.page(t, "/machines"), "attic") {
		t.Error("the page doesn't suggest attic")
	}
	status, body := s.post(t, "/machines", url.Values{"action": {"check"}, "machine": {"attic"}})
	if status != http.StatusOK || !strings.Contains(body, "Connected to attic over SSH: Linux x86_64") || !strings.Contains(body, "ibx will install") {
		t.Fatalf("checking attic answered %d\n%s", status, body)
	}
	if len(ops.added) != 0 {
		t.Fatalf("the dashboard added %v before the person approved", ops.added)
	}
	status, body = s.post(t, "/machines", url.Values{"action": {"add"}, "machine": {"attic"}})
	if status != http.StatusOK || !strings.Contains(body, "Added attic to the Pool") || !strings.Contains(body, "ibx 1.2.3") {
		t.Errorf("approving attic answered %d\n%s", status, body)
	}
	if !slices.Equal(ops.added, []string{"attic"}) {
		t.Errorf("the dashboard added %v, want attic", ops.added)
	}
	if status, _ := s.post(t, "/machines", url.Values{"action": {"add"}, "machine": {"attic"}}); status != http.StatusUnprocessableEntity {
		t.Errorf("approving attic a second time answered %d", status)
	}
}

func TestDecliningAMachineInstallsNothing(t *testing.T) {
	ops := newManaged()
	s := open(t, ops, defaults())
	s.post(t, "/machines", url.Values{"action": {"check"}, "machine": {"attic"}})
	status, body := s.post(t, "/machines", url.Values{"action": {"decline"}, "machine": {"attic"}})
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
	s := open(t, ops, defaults())
	status, body := s.post(t, "/machines", url.Values{"action": {"check"}, "machine": {"attic"}})
	if status != http.StatusUnprocessableEntity || !strings.Contains(body, "rsync is missing on attic") || strings.Contains(body, `value="add"`) {
		t.Errorf("checking attic answered %d\n%s", status, body)
	}
	if !slices.Equal(ops.declined, []string{"attic"}) {
		t.Errorf("declined %v, want attic", ops.declined)
	}
}

func TestRemovingAMachineAsksFirst(t *testing.T) {
	ops := newManaged()
	s := open(t, ops, defaults())
	status, body := s.post(t, "/machines", url.Values{"action": {"remove"}, "machine": {"desk"}})
	if status != http.StatusOK || !strings.Contains(body, "Remove desk") || len(ops.removed) != 0 {
		t.Fatalf("asking to remove desk answered %d and removed %v\n%s", status, ops.removed, body)
	}
	status, body = s.post(t, "/machines", url.Values{"action": {"remove"}, "machine": {"desk"}, "confirmed": {"yes"}})
	if status != http.StatusOK || !strings.Contains(body, "Removed desk") {
		t.Errorf("removing desk answered %d\n%s", status, body)
	}
	s.post(t, "/machines", url.Values{"action": {"forget"}, "machine": {"laptop"}, "confirmed": {"yes"}})
	if want := []string{"remove desk", "forget laptop"}; !slices.Equal(ops.removed, want) {
		t.Errorf("removed %v, want %v", ops.removed, want)
	}
}

func TestADashboardWithoutATerminalAddsNoMachine(t *testing.T) {
	t.Parallel()
	ops := newManaged()
	s := open(t, ops, defaults())
	status, body := s.post(t, "/machines", url.Values{"action": {"check"}, "machine": {"attic"}})
	if status != http.StatusOK || !strings.Contains(body, "ibx machine add attic") || strings.Contains(body, `value="add"`) {
		t.Errorf("checking attic answered %d\n%s", status, body)
	}
	if status, _ := s.post(t, "/machines", url.Values{"action": {"add"}, "machine": {"attic"}}); status != http.StatusForbidden {
		t.Errorf("adding attic answered %d, want %d", status, http.StatusForbidden)
	}
	if len(ops.added) != 0 || !slices.Equal(ops.declined, []string{"attic"}) {
		t.Errorf("added %v and declined %v, want only attic declined", ops.added, ops.declined)
	}
}
