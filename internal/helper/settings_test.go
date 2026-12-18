package helper

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func askSettings(t *testing.T, state string, changes ...SettingChange) (Settings, string) {
	t.Helper()
	return ask[Settings](t, Request{Op: OpSettings, State: state, Settings: changes})
}

func TestAMachineWithoutSettingsHasTheDefaults(t *testing.T) {
	got, failure := askSettings(t, t.TempDir())
	want := Settings{UnattendedLimit: 5 * time.Minute, OnlyWhenPluggedIn: true, OnlyWhenOthersAreFull: Never, LowPriority: Never}
	if failure != "" || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v and %q, want %+v", got, failure, want)
	}
}

func TestChangedSettingsKeepTheOthersInTheFile(t *testing.T) {
	state := t.TempDir()
	path := filepath.Join(state, settingsFile)
	if err := os.WriteFile(path, []byte("unattended_limit = \"2m\"\nfuture_setting = \"kept\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, failure := askSettings(t, state, SettingChange{Name: "paused", Value: "true"}, SettingChange{Name: "run_limit", Value: "3"})
	want := Settings{Paused: true, RunLimit: 3, UnattendedLimit: 2 * time.Minute, OnlyWhenPluggedIn: true, OnlyWhenOthersAreFull: Never, LowPriority: Never}
	if failure != "" || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v and %q, want %+v", got, failure, want)
	}
	if again, _ := askSettings(t, state); !reflect.DeepEqual(again, want) {
		t.Errorf("read back %+v, want %+v", again, want)
	}
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(file), `future_setting = "kept"`) {
		t.Errorf("the file lost a setting this helper doesn't know:\n%s", file)
	}
}

func TestARefusedChangeLeavesTheSettingsAlone(t *testing.T) {
	state := t.TempDir()
	askSettings(t, state, SettingChange{Name: "run_limit", Value: "2"})

	for _, change := range []SettingChange{
		{Name: "run_limit", Value: "-1"},
		{Name: "unattended_limit", Value: "0s"},
		{Name: "paused", Value: "maybe"},
		{Name: "colour", Value: "blue"},
		{Name: "low_priority", Value: "sometimes"},
		{Name: "only_when_idle", Value: "soon"},
	} {
		if _, failure := askSettings(t, state, change); !strings.Contains(failure, change.Name) {
			t.Errorf("changing %s to %q answered %q, want an error naming the setting", change.Name, change.Value, failure)
		}
	}
	want := Settings{RunLimit: 2, UnattendedLimit: 5 * time.Minute, OnlyWhenPluggedIn: true, OnlyWhenOthersAreFull: Never, LowPriority: Never}
	if got, _ := askSettings(t, state); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v after refused changes, want %+v", got, want)
	}
}

func TestSettingsPrintNoLimitAsNone(t *testing.T) {
	got := map[string]string{}
	for _, v := range (Settings{UnattendedLimit: 90 * time.Second}).Values() {
		got[v.Name] = v.Value
	}
	want := map[string]string{"paused": "false", "run_limit": "none", "unattended_limit": "1m30s", "not_while_running": "none"}
	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s printed %q, want %q", name, got[name], value)
		}
	}
}

func TestEachAvailabilityRuleIsStoredOnTheMachine(t *testing.T) {
	state := t.TempDir()
	_, failure := askSettings(t, state,
		SettingChange{Name: "only_when_idle", Value: "true"},
		SettingChange{Name: "only_when_plugged_in", Value: "false"},
		SettingChange{Name: "not_while_running", Value: "steam, cs2"},
		SettingChange{Name: "only_when_others_are_full", Value: "while in use"},
		SettingChange{Name: "low_priority", Value: "always"},
	)
	if failure != "" {
		t.Fatal(failure)
	}
	want := Settings{
		UnattendedLimit:       5 * time.Minute,
		OnlyWhenIdle:          true,
		NotWhileRunning:       []string{"steam", "cs2"},
		OnlyWhenOthersAreFull: WhileInUse,
		LowPriority:           Always,
	}
	if got, _ := askSettings(t, state); !reflect.DeepEqual(got, want) {
		t.Errorf("read back %+v, want %+v", got, want)
	}
	got := map[string]string{}
	for _, v := range want.Values() {
		got[v.Name] = v.Value
	}
	if got["not_while_running"] != "steam, cs2" || got["only_when_others_are_full"] != "while in use" {
		t.Errorf("the rules printed as %v", got)
	}
	if again, _ := askSettings(t, state, SettingChange{Name: "not_while_running", Value: "none"}); len(again.NotWhileRunning) != 0 {
		t.Errorf("not_while_running none left %q", again.NotWhileRunning)
	}
}

func TestTheSenderTakesRunsLastAndAtLowPriorityWhileInUse(t *testing.T) {
	state := t.TempDir()
	got, failure := ask[Settings](t, Request{Op: OpSettings, State: state, Sender: true})
	if failure != "" || got.OnlyWhenOthersAreFull != WhileInUse || got.LowPriority != WhileInUse || !got.OnlyWhenPluggedIn {
		t.Fatalf("the Sender's defaults are %+v, %q", got, failure)
	}
	if again, _ := askSettings(t, state); again.OnlyWhenOthersAreFull != WhileInUse {
		t.Errorf("another Sender reaching the same Machine sees %+v, want the Sender's defaults", again)
	}
	changed, _ := ask[Settings](t, Request{Op: OpSettings, State: state, Sender: true, Settings: []SettingChange{{Name: "low_priority", Value: "never"}}})
	if changed.LowPriority != Never {
		t.Errorf("the Sender's low_priority after a change is %q, want never", changed.LowPriority)
	}
}
