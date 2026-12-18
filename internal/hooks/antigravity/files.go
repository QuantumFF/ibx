package antigravity

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/QuantumFF/ibx/internal/hooks/jsonfile"
)

const (
	hookName = "ibx"
	Rule     = "command(ibx run --agent antigravity --sandboxed)"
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
	hooks, err := jsonfile.Read(f.Hooks)
	if err != nil {
		return err
	}
	entry, err := jsonfile.Raw(map[string][]hookGroup{
		"PreToolUse": {{Matcher: "^" + shellTool + "$", Hooks: []hookHandler{{Type: "command", Command: command, Timeout: 30}}}},
	})
	if err != nil {
		return err
	}
	hooks.Set(hookName, entry)
	return jsonfile.Write(f.Hooks, hooks)
}

func (f Files) removeHook() (bool, error) {
	hooks, err := jsonfile.Read(f.Hooks)
	if err != nil {
		return false, err
	}
	if _, found := hooks.Get(hookName); !found {
		return false, nil
	}
	hooks.Delete(hookName)
	return true, jsonfile.Write(f.Hooks, hooks)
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
	top, err := jsonfile.Read(f.Settings)
	if err != nil {
		return err
	}
	var permissions jsonfile.Object
	if raw, found := top.Get("permissions"); found {
		if err := json.Unmarshal(raw, &permissions); err != nil {
			return fmt.Errorf("permissions in %s: %w", f.Settings, err)
		}
	}
	var allow []string
	if raw, found := permissions.Get("allow"); found {
		if err := json.Unmarshal(raw, &allow); err != nil {
			return fmt.Errorf("permissions.allow in %s: %w", f.Settings, err)
		}
	}
	changed, err := jsonfile.Raw(change(allow))
	if err != nil {
		return err
	}
	permissions.Set("allow", changed)
	raw, err := permissions.Raw()
	if err != nil {
		return err
	}
	top.Set("permissions", raw)
	return jsonfile.Write(f.Settings, top)
}

func (f Files) addRule() error {
	return f.changeRule(func(allow []string) []string {
		if slices.Contains(allow, Rule) {
			return allow
		}
		return append(allow, Rule)
	})
}

func (f Files) removeRule() (bool, error) {
	if has, err := f.hasRule(); err != nil || !has {
		return false, err
	}
	return true, f.changeRule(func(allow []string) []string {
		return slices.DeleteFunc(allow, func(r string) bool { return r == Rule })
	})
}
