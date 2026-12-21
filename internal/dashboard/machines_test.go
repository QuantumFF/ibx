package dashboard_test

import (
	"encoding/json"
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

type shownMachine struct {
	Name         string `json:"name"`
	Sender       bool   `json:"sender"`
	Unchangeable string `json:"unchangeable"`
	Paused       bool   `json:"paused"`
	Settings     []struct {
		Name    string   `json:"name"`
		Value   string   `json:"value"`
		Choices []string `json:"choices"`
		Hint    string   `json:"hint"`
	} `json:"settings"`
}

func machineSettings(t *testing.T, s session) map[string]shownMachine {
	t.Helper()
	status, body := s.get(t, "/api/machines/settings")
	var list []shownMachine
	if err := json.Unmarshal([]byte(body), &list); status != http.StatusOK || err != nil {
		t.Fatalf("/api/machines/settings answered %d %q: %v", status, body, err)
	}
	byName := map[string]shownMachine{}
	for _, m := range list {
		byName[m.Name] = m
	}
	return byName
}

func TestTheSettingsAPIGivesEverySettingWithItsChoices(t *testing.T) {
	desk := machineSettings(t, open(t, newManaged(), defaults()))["desk"]
	var names []string
	for _, v := range desk.Settings {
		names = append(names, v.Name)
		switch v.Name {
		case "unattended_limit":
			if v.Value != "5m0s" || v.Hint != "a time such as 5m or 1h30m" || len(v.Choices) != 0 {
				t.Errorf("desk's unattended_limit is %+v, want 5m0s with a hint and no choices", v)
			}
		case "low_priority":
			if v.Value != "never" || !slices.Equal(v.Choices, []string{"never", "while in use", "always"}) {
				t.Errorf("desk's low_priority is %+v, want never with three choices", v)
			}
		}
	}
	if !slices.Equal(names, helper.SettingNames()) {
		t.Errorf("the API gives desk the settings %v, want %v", names, helper.SettingNames())
	}
	if desk.Paused || desk.Unchangeable != "" {
		t.Errorf("desk is %+v, want it running and changeable", desk)
	}
}

func TestTheSettingsAPIGivesAnOfflineMachinesReasonAndNoSettings(t *testing.T) {
	laptop := machineSettings(t, open(t, newManaged(), defaults()))["laptop"]
	if laptop.Unchangeable != "the Machine laptop is offline, and its settings live on it" || len(laptop.Settings) != 0 {
		t.Errorf("laptop is %+v, want the reason and no settings", laptop)
	}
}

func TestChangingSettingsSendsOnlyWhatChanged(t *testing.T) {
	ops := newManaged()
	s := open(t, ops, defaults())
	var fields []map[string]string
	for _, v := range ops.settings["desk"].Values() {
		field := map[string]string{"name": v.Name, "value": v.Value, "was": v.Value}
		if v.Name == "run_limit" {
			field["value"] = "3"
		}
		fields = append(fields, field)
	}
	status, body := s.act(t, "/api/machines/settings", map[string]any{"machine": "desk", "settings": fields})
	if status != http.StatusOK || strings.TrimSpace(body) != `{"notice":"Saved the settings of desk."}` {
		t.Errorf("saving answered %d %q", status, body)
	}
	want := []helper.SettingChange{{Name: "run_limit", Value: "3"}}
	if !slices.Equal(ops.changes, want) {
		t.Errorf("the dashboard sent %+v, want %+v", ops.changes, want)
	}
}

func TestSavingUnchangedSettingsSendsNothing(t *testing.T) {
	ops := newManaged()
	s := open(t, ops, defaults())
	fields := []map[string]string{{"name": "run_limit", "value": "none", "was": "none"}}
	status, body := s.act(t, "/api/machines/settings", map[string]any{"machine": "desk", "settings": fields})
	if status != http.StatusOK || strings.TrimSpace(body) != `{"notice":"Nothing changed for desk."}` || len(ops.changes) != 0 {
		t.Errorf("saving nothing answered %d %q and sent %+v", status, body, ops.changes)
	}
}

func TestPauseAndResumeChangeTheSetting(t *testing.T) {
	ops := newManaged()
	s := open(t, ops, defaults())
	if status, body := s.act(t, "/api/machines/pause", map[string]any{"machine": "desk", "paused": true}); status != http.StatusOK || strings.TrimSpace(body) != `{"notice":"Paused desk."}` {
		t.Errorf("pausing answered %d %q", status, body)
	}
	if !machineSettings(t, s)["desk"].Paused {
		t.Error("the API doesn't show desk Paused")
	}
	if status, body := s.act(t, "/api/machines/pause", map[string]any{"machine": "desk", "paused": false}); status != http.StatusOK || strings.TrimSpace(body) != `{"notice":"Resumed desk."}` {
		t.Errorf("resuming answered %d %q", status, body)
	}
	if ops.settings["desk"].Paused {
		t.Error("desk is still Paused")
	}
}

func TestChangingAnOfflineMachineSaysWhy(t *testing.T) {
	s := open(t, newManaged(), defaults())
	reason := "the Machine laptop is offline, and its settings live on it"
	if status, body := s.act(t, "/api/machines/pause", map[string]any{"machine": "laptop", "paused": true}); status != http.StatusConflict || strings.TrimSpace(body) != reason {
		t.Errorf("pausing an offline Machine answered %d %q", status, body)
	}
	fields := []map[string]string{{"name": "run_limit", "value": "3", "was": "none"}}
	if status, body := s.act(t, "/api/machines/settings", map[string]any{"machine": "laptop", "settings": fields}); status != http.StatusConflict || strings.TrimSpace(body) != reason {
		t.Errorf("changing an offline Machine answered %d %q", status, body)
	}
}

func TestTheMachinesPageIsInTheAppAndAddingAndRemovingStayReachable(t *testing.T) {
	s := open(t, newManaged(), defaults())
	if body := s.page(t, "/machines"); strings.Contains(body, `name="setting.`) {
		t.Errorf("/machines is still the server-rendered page\n%s", body)
	}
	body := s.page(t, "/machines/manage")
	for _, want := range []string{`id="add-name"`, `id="remove-desk"`, `id="forget-laptop"`} {
		if !strings.Contains(body, want) {
			t.Errorf("/machines/manage has no %s\n%s", want, body)
		}
	}
	if strings.Contains(body, `name="setting.`) {
		t.Errorf("/machines/manage still changes settings\n%s", body)
	}
}

func TestAddingAMachineWaitsForApproval(t *testing.T) {
	ops := newManaged()
	s := open(t, ops, fromTerminal())
	if !strings.Contains(s.page(t, "/machines/manage"), "attic") {
		t.Error("the page doesn't suggest attic")
	}
	status, body := s.post(t, "/machines/manage", url.Values{"action": {"check"}, "machine": {"attic"}})
	if status != http.StatusOK || !strings.Contains(body, "Connected to attic over SSH: Linux x86_64") || !strings.Contains(body, "ibx will install") {
		t.Fatalf("checking attic answered %d\n%s", status, body)
	}
	if len(ops.added) != 0 {
		t.Fatalf("the dashboard added %v before the person approved", ops.added)
	}
	status, body = s.post(t, "/machines/manage", url.Values{"action": {"add"}, "machine": {"attic"}})
	if status != http.StatusOK || !strings.Contains(body, "Added attic to the Pool") || !strings.Contains(body, "ibx 1.2.3") {
		t.Errorf("approving attic answered %d\n%s", status, body)
	}
	if !slices.Equal(ops.added, []string{"attic"}) {
		t.Errorf("the dashboard added %v, want attic", ops.added)
	}
	if status, _ := s.post(t, "/machines/manage", url.Values{"action": {"add"}, "machine": {"attic"}}); status != http.StatusUnprocessableEntity {
		t.Errorf("approving attic a second time answered %d", status)
	}
}

func TestDecliningAMachineInstallsNothing(t *testing.T) {
	ops := newManaged()
	s := open(t, ops, defaults())
	s.post(t, "/machines/manage", url.Values{"action": {"check"}, "machine": {"attic"}})
	status, body := s.post(t, "/machines/manage", url.Values{"action": {"decline"}, "machine": {"attic"}})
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
	status, body := s.post(t, "/machines/manage", url.Values{"action": {"check"}, "machine": {"attic"}})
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
	status, body := s.post(t, "/machines/manage", url.Values{"action": {"remove"}, "machine": {"desk"}})
	if status != http.StatusOK || !strings.Contains(body, "Remove desk") || len(ops.removed) != 0 {
		t.Fatalf("asking to remove desk answered %d and removed %v\n%s", status, ops.removed, body)
	}
	status, body = s.post(t, "/machines/manage", url.Values{"action": {"remove"}, "machine": {"desk"}, "confirmed": {"yes"}})
	if status != http.StatusOK || !strings.Contains(body, "Removed desk") {
		t.Errorf("removing desk answered %d\n%s", status, body)
	}
	s.post(t, "/machines/manage", url.Values{"action": {"forget"}, "machine": {"laptop"}, "confirmed": {"yes"}})
	if want := []string{"remove desk", "forget laptop"}; !slices.Equal(ops.removed, want) {
		t.Errorf("removed %v, want %v", ops.removed, want)
	}
}

func TestADashboardWithoutATerminalAddsNoMachine(t *testing.T) {
	t.Parallel()
	ops := newManaged()
	s := open(t, ops, defaults())
	status, body := s.post(t, "/machines/manage", url.Values{"action": {"check"}, "machine": {"attic"}})
	if status != http.StatusOK || !strings.Contains(body, "ibx machine add attic") || strings.Contains(body, `value="add"`) {
		t.Errorf("checking attic answered %d\n%s", status, body)
	}
	if status, _ := s.post(t, "/machines/manage", url.Values{"action": {"add"}, "machine": {"attic"}}); status != http.StatusForbidden {
		t.Errorf("adding attic answered %d, want %d", status, http.StatusForbidden)
	}
	if len(ops.added) != 0 || !slices.Equal(ops.declined, []string{"attic"}) {
		t.Errorf("added %v and declined %v, want only attic declined", ops.added, ops.declined)
	}
}
