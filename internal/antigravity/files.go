package antigravity

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

const (
	hookName = "ibx"
	Rule     = "command(ibx run)"
)

type Files struct {
	Hooks    string
	Settings string
}

func FilesIn(home string) Files {
	return Files{
		Hooks:    filepath.Join(home, ".gemini", "config", "hooks.json"),
		Settings: filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"),
	}
}

type hookHandler struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

type hookGroup struct {
	Matcher string        `json:"matcher"`
	Hooks   []hookHandler `json:"hooks"`
}

func (f Files) installHook(command string) error {
	hooks, err := readObject(f.Hooks)
	if err != nil {
		return err
	}
	entry, err := json.Marshal(map[string][]hookGroup{
		"PreToolUse": {{Matcher: "^" + shellTool + "$", Hooks: []hookHandler{{Type: "command", Command: command, Timeout: 30}}}},
	})
	if err != nil {
		return err
	}
	hooks[hookName] = entry
	return writeObject(f.Hooks, hooks)
}

func (f Files) removeHook() (bool, error) {
	hooks, err := readObject(f.Hooks)
	if err != nil {
		return false, err
	}
	if _, found := hooks[hookName]; !found {
		return false, nil
	}
	delete(hooks, hookName)
	return true, writeObject(f.Hooks, hooks)
}

type cliSettings struct {
	AgentMode             *string `json:"agentMode"`
	EnableTerminalSandbox bool    `json:"enableTerminalSandbox"`
	Permissions           struct {
		Allow []string `json:"allow"`
	} `json:"permissions"`
}

func (f Files) readSettings() (cliSettings, error) {
	var s cliSettings
	data, err := os.ReadFile(f.Settings)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("%s is not valid JSON, so ibx leaves it alone: %w", f.Settings, err)
	}
	return s, nil
}

func (f Files) sandboxOn() (bool, error) {
	s, err := f.readSettings()
	return s.EnableTerminalSandbox || s.AgentMode == nil || *s.AgentMode == "auto", err
}

func (f Files) hasRule() (bool, error) {
	s, err := f.readSettings()
	return slices.Contains(s.Permissions.Allow, Rule), err
}

func (f Files) changeRule(change func([]string) []string) error {
	top, err := readObject(f.Settings)
	if err != nil {
		return err
	}
	permissions := map[string]json.RawMessage{}
	if raw, found := top["permissions"]; found {
		if err := json.Unmarshal(raw, &permissions); err != nil {
			return fmt.Errorf("permissions in %s: %w", f.Settings, err)
		}
	}
	var allow []string
	if raw, found := permissions["allow"]; found {
		if err := json.Unmarshal(raw, &allow); err != nil {
			return fmt.Errorf("permissions.allow in %s: %w", f.Settings, err)
		}
	}
	if permissions["allow"], err = json.Marshal(change(allow)); err != nil {
		return err
	}
	if top["permissions"], err = json.Marshal(permissions); err != nil {
		return err
	}
	return writeObject(f.Settings, top)
}

func (f Files) addRule() error {
	return f.changeRule(func(allow []string) []string {
		if slices.Contains(allow, Rule) {
			return allow
		}
		return append(allow, Rule)
	})
}

func (f Files) removeRule() error {
	if has, err := f.hasRule(); err != nil || !has {
		return err
	}
	return f.changeRule(func(allow []string) []string {
		return slices.DeleteFunc(allow, func(r string) bool { return r == Rule })
	})
}

func readObject(path string) (map[string]json.RawMessage, error) {
	object := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return object, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &object); err != nil {
		return nil, fmt.Errorf("%s is not a JSON object, so ibx leaves it alone: %w", path, err)
	}
	return object, nil
}

func writeObject(path string, object map[string]json.RawMessage) error {
	data, err := json.MarshalIndent(object, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	partial := path + ".ibx-partial"
	if err := os.WriteFile(partial, append(data, '\n'), mode); err != nil {
		return err
	}
	return os.Rename(partial, path)
}
