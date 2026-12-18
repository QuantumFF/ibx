package claudecode

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/QuantumFF/ibx/internal/hooks/jsonfile"
)

const (
	event       = "PreToolUse"
	hookArgs    = " hook " + Agent
	timeout     = 30
	allowRule   = "Bash(ibx run *)"
	sandboxRule = "ibx run *"
)

func SettingsFile(getenv func(string) string) string {
	if dir := getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return filepath.Join(dir, "settings.json")
	}
	return filepath.Join(getenv("HOME"), ".claude", "settings.json")
}

func HookCommand(ibx string) string {
	return "'" + strings.ReplaceAll(ibx, "'", `'\''`) + "'" + hookArgs
}

type group struct {
	Matcher string    `json:"matcher,omitempty"`
	Hooks   []handler `json:"hooks"`
}

type handler struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"`
}

func Install(settingsFile, ibx string) (approvals []string, err error) {
	s, err := jsonfile.Read(settingsFile)
	if err != nil {
		return nil, err
	}
	groups, err := s.HookGroups(event)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settingsFile, err)
	}
	groups, err = jsonfile.WithoutHandlers(groups, isOurs)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settingsFile, err)
	}
	ours, err := jsonfile.Raw(group{Matcher: "Bash", Hooks: []handler{{Type: "command", Command: HookCommand(ibx), Timeout: timeout}}})
	if err != nil {
		return nil, err
	}
	if err := s.SetHookGroups(event, append(groups, ours)); err != nil {
		return nil, err
	}
	if err := jsonfile.Write(settingsFile, s); err != nil {
		return nil, err
	}
	return approvalsNeeded(s, settingsFile), nil
}

func Remove(settingsFile string) error {
	s, err := jsonfile.Read(settingsFile)
	if err != nil {
		return err
	}
	groups, err := s.HookGroups(event)
	if err != nil {
		return fmt.Errorf("%s: %w", settingsFile, err)
	}
	kept, err := jsonfile.WithoutHandlers(groups, isOurs)
	if err != nil {
		return fmt.Errorf("%s: %w", settingsFile, err)
	}
	if slices.EqualFunc(kept, groups, func(a, b json.RawMessage) bool { return string(a) == string(b) }) {
		return nil
	}
	if err := s.SetHookGroups(event, kept); err != nil {
		return err
	}
	return jsonfile.Write(settingsFile, s)
}

func isOurs(raw json.RawMessage) bool {
	var h handler
	if json.Unmarshal(raw, &h) != nil {
		return false
	}
	before, found := strings.CutSuffix(h.Command, hookArgs)
	return found && strings.HasSuffix(strings.Trim(before, `'"`), "ibx")
}

type approvalSettings struct {
	DisableAllHooks bool `json:"disableAllHooks"`
	Permissions     struct {
		Allow       []string `json:"allow"`
		DefaultMode string   `json:"defaultMode"`
	} `json:"permissions"`
	Sandbox struct {
		Enabled          bool     `json:"enabled"`
		ExcludedCommands []string `json:"excludedCommands"`
	} `json:"sandbox"`
}

func approvalsNeeded(s jsonfile.Object, settingsFile string) []string {
	raw, err := s.Raw()
	if err != nil {
		return nil
	}
	var a approvalSettings
	_ = json.Unmarshal(raw, &a)
	var notes []string
	if a.DisableAllHooks {
		notes = append(notes, fmt.Sprintf("disableAllHooks is true in %s, so Claude Code runs no hooks, this one included. Set it to false for Routing to work.", settingsFile))
	}
	allowed := a.Permissions.DefaultMode == "bypassPermissions" || slices.ContainsFunc(a.Permissions.Allow, func(rule string) bool {
		return slices.Contains([]string{"Bash", "Bash(*)", "Bash(ibx *)", "Bash(ibx:*)", allowRule, "Bash(ibx run:*)"}, rule)
	})
	if !allowed {
		notes = append(notes, fmt.Sprintf("Claude Code checks its permission rules against the ibx call that replaces a command, so it asks you before each command ibx sends. To let them through, add %q to permissions.allow in %s. Every command an agent sends through ibx then runs without asking.", allowRule, settingsFile))
	}
	excluded := slices.ContainsFunc(a.Sandbox.ExcludedCommands, func(rule string) bool {
		return slices.Contains([]string{"ibx *", "ibx:*", sandboxRule, "ibx run:*"}, rule)
	})
	if a.Sandbox.Enabled && !excluded {
		notes = append(notes, fmt.Sprintf("Claude Code's sandbox is on, and it blocks the SSH connections ibx needs to reach a Machine. To let ibx out, add %q to sandbox.excludedCommands in %s. Commands sent through ibx then run outside the sandbox too, on a Machine.", sandboxRule, settingsFile))
	}
	return notes
}
