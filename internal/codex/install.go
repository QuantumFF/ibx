package codex

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	hookSuffix  = " hook codex"
	hookTimeout = 30
	hooksFile   = "hooks.json"
	configFile  = "config.toml"
)

const Rule = `prefix_rule(
    pattern = ["ibx", "run", "--agent", "codex", "--sandboxed"],
    decision = "allow",
    justification = "ibx reaches its Machines over SSH, which Codex's sandbox blocks",
)
`

type Home struct {
	Path string
}

func FindHome(getenv func(string) string) (Home, error) {
	path := getenv("CODEX_HOME")
	if path == "" {
		home := getenv("HOME")
		if home == "" {
			return Home{}, errors.New("neither CODEX_HOME nor HOME is set, so ibx can't find Codex's settings")
		}
		path = filepath.Join(home, ".codex")
	}
	abs, err := filepath.Abs(path)
	return Home{Path: abs}, err
}

func (h Home) RulePath() string {
	return filepath.Join(h.Path, "rules", "ibx.rules")
}

func (h Home) hooksPath() string {
	return filepath.Join(h.Path, hooksFile)
}

func (h Home) RuleAgreed() (bool, error) {
	data, err := os.ReadFile(h.RulePath())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return string(data) == Rule, err
}

type Installed struct {
	NeedsApproval bool
	OtherRewrites []string
}

func HookCommand(ibx string) string {
	return "'" + strings.ReplaceAll(ibx, "'", `'\''`) + "'" + hookSuffix
}

func (h Home) Install(ibx string) (Installed, error) {
	if err := os.MkdirAll(filepath.Dir(h.RulePath()), 0o755); err != nil {
		return Installed{}, err
	}
	if err := os.WriteFile(h.RulePath(), []byte(Rule), 0o644); err != nil {
		return Installed{}, err
	}
	file, err := h.loadHooks()
	if err != nil {
		return Installed{}, err
	}
	command := HookCommand(ibx)
	group, handler, changed := file.place(command)
	if err := h.saveHooks(file); err != nil {
		return Installed{}, err
	}
	config, err := h.loadConfig()
	if err != nil {
		return Installed{}, err
	}
	key := fmt.Sprintf("%s:pre_tool_use:%d:%d", h.hooksPath(), group, handler)
	trusted := config.Hooks.State[key].TrustedHash != ""
	others := append(file.otherShellHooks(), config.otherShellHooks()...)
	return Installed{NeedsApproval: changed || !trusted, OtherRewrites: others}, nil
}

func (h Home) Remove() error {
	if err := os.Remove(h.RulePath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	file, err := h.loadHooks()
	if err != nil {
		return err
	}
	if !file.drop() {
		return nil
	}
	return h.saveHooks(file)
}

type hooksJSON map[string]any

func (h Home) loadHooks() (hooksJSON, error) {
	data, err := os.ReadFile(h.hooksPath())
	if errors.Is(err, fs.ErrNotExist) {
		return hooksJSON{}, nil
	}
	if err != nil {
		return nil, err
	}
	file := hooksJSON{}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("%s: %w", h.hooksPath(), err)
	}
	return file, nil
}

func (h Home) saveHooks(file hooksJSON) error {
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	tmp := h.hooksPath() + ".ibx"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, h.hooksPath())
}

func (file hooksJSON) preToolUse() []any {
	events, _ := file["hooks"].(map[string]any)
	groups, _ := events["PreToolUse"].([]any)
	return groups
}

func (file hooksJSON) setPreToolUse(groups []any) {
	events, ok := file["hooks"].(map[string]any)
	if !ok {
		events = map[string]any{}
		file["hooks"] = events
	}
	if len(groups) == 0 {
		delete(events, "PreToolUse")
		return
	}
	events["PreToolUse"] = groups
}

func handlers(group any) []any {
	g, _ := group.(map[string]any)
	list, _ := g["hooks"].([]any)
	return list
}

func handlerCommand(handler any) string {
	h, _ := handler.(map[string]any)
	command, _ := h["command"].(string)
	return command
}

func isIBX(handler any) bool {
	return strings.HasSuffix(handlerCommand(handler), hookSuffix)
}

func (file hooksJSON) place(command string) (group, handler int, changed bool) {
	groups := file.preToolUse()
	for g, grp := range groups {
		for i, hd := range handlers(grp) {
			if !isIBX(hd) {
				continue
			}
			entry := hd.(map[string]any)
			changed = entry["command"] != command || fmt.Sprint(entry["timeout"]) != fmt.Sprint(hookTimeout)
			entry["command"] = command
			entry["timeout"] = hookTimeout
			return g, i, changed
		}
	}
	groups = append(groups, map[string]any{
		"matcher": "Bash",
		"hooks":   []any{map[string]any{"type": "command", "command": command, "timeout": hookTimeout}},
	})
	file.setPreToolUse(groups)
	return len(groups) - 1, 0, true
}

func (file hooksJSON) drop() bool {
	var kept []any
	dropped := false
	for _, grp := range file.preToolUse() {
		var rest []any
		for _, hd := range handlers(grp) {
			if isIBX(hd) {
				dropped = true
				continue
			}
			rest = append(rest, hd)
		}
		if len(rest) > 0 {
			grp.(map[string]any)["hooks"] = rest
			kept = append(kept, grp)
		}
	}
	if dropped {
		file.setPreToolUse(kept)
	}
	return dropped
}

func (file hooksJSON) otherShellHooks() []string {
	var others []string
	for _, grp := range file.preToolUse() {
		g, _ := grp.(map[string]any)
		matcher, _ := g["matcher"].(string)
		if !matchesShell(matcher) {
			continue
		}
		for _, hd := range handlers(grp) {
			if command := handlerCommand(hd); command != "" && !isIBX(hd) {
				others = append(others, command)
			}
		}
	}
	return others
}

type configTOML struct {
	Hooks struct {
		PreToolUse []struct {
			Matcher string `toml:"matcher"`
			Hooks   []struct {
				Command string `toml:"command"`
			} `toml:"hooks"`
		} `toml:"PreToolUse"`
		State map[string]struct {
			TrustedHash string `toml:"trusted_hash"`
		} `toml:"state"`
	} `toml:"hooks"`
}

func (h Home) loadConfig() (configTOML, error) {
	var config configTOML
	path := filepath.Join(h.Path, configFile)
	_, err := toml.DecodeFile(path, &config)
	if errors.Is(err, fs.ErrNotExist) {
		return config, nil
	}
	if err != nil {
		return config, fmt.Errorf("%s: %w", path, err)
	}
	return config, nil
}

func (config configTOML) otherShellHooks() []string {
	var others []string
	for _, g := range config.Hooks.PreToolUse {
		if !matchesShell(g.Matcher) {
			continue
		}
		for _, hd := range g.Hooks {
			if hd.Command != "" && !strings.HasSuffix(hd.Command, hookSuffix) {
				others = append(others, hd.Command)
			}
		}
	}
	return others
}

func matchesShell(matcher string) bool {
	if matcher == "" || matcher == "*" {
		return true
	}
	re, err := regexp.Compile(matcher)
	return err != nil || re.MatchString("Bash")
}
