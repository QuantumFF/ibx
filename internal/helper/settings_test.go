package helper

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func askSettings(t *testing.T, state string, changes ...SettingChange) (Settings, string) {
	t.Helper()
	request, err := json.Marshal(Request{Op: OpSettings, State: state, Settings: changes})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Serve(bytes.NewReader(append(request, '\n')), &out); err != nil {
		t.Fatal(err)
	}
	kind, payload, err := readFrame(&out)
	if err != nil {
		t.Fatal(err)
	}
	if kind == frameError {
		return Settings{}, string(payload)
	}
	var s Settings
	if err := json.Unmarshal(payload, &s); err != nil {
		t.Fatal(err)
	}
	return s, ""
}

func TestAMachineWithoutSettingsHasTheDefaults(t *testing.T) {
	got, failure := askSettings(t, t.TempDir())
	want := Settings{UnattendedLimit: 5 * time.Minute}
	if failure != "" || got != want {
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
	want := Settings{Paused: true, RunLimit: 3, UnattendedLimit: 2 * time.Minute}
	if failure != "" || got != want {
		t.Errorf("got %+v and %q, want %+v", got, failure, want)
	}
	if again, _ := askSettings(t, state); again != want {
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
	} {
		if _, failure := askSettings(t, state, change); !strings.Contains(failure, change.Name) {
			t.Errorf("changing %s to %q answered %q, want an error naming the setting", change.Name, change.Value, failure)
		}
	}
	want := Settings{RunLimit: 2, UnattendedLimit: 5 * time.Minute}
	if got, _ := askSettings(t, state); got != want {
		t.Errorf("got %+v after refused changes, want %+v", got, want)
	}
}

func TestSettingsPrintNoLimitAsNone(t *testing.T) {
	got := map[string]string{}
	for _, v := range (Settings{UnattendedLimit: 90 * time.Second}).Values() {
		got[v.Name] = v.Value
	}
	want := map[string]string{"paused": "false", "run_limit": "none", "unattended_limit": "1m30s"}
	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s printed %q, want %q", name, got[name], value)
		}
	}
}
