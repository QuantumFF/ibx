package codex

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/QuantumFF/ibx/internal/hooks/jsonfile"
)

const (
	event       = "PreToolUse"
	hookArgs    = " hook " + Agent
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

func (h Home) HooksPath() string {
	return filepath.Join(h.Path, hooksFile)
}

func (h Home) ruleAgreed() (bool, error) {
	data, err := os.ReadFile(h.RulePath())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return string(data) == Rule, err
}

func (h Home) writeRule() error {
	if err := os.MkdirAll(filepath.Dir(h.RulePath()), 0o755); err != nil {
		return err
	}
	return os.WriteFile(h.RulePath(), []byte(Rule), 0o644)
}

func (h Home) removeRule() (bool, error) {
	err := os.Remove(h.RulePath())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func HookCommand(ibx string) string {
	return "'" + strings.ReplaceAll(ibx, "'", `'\''`) + "'" + hookArgs
}

type handler struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

type group struct {
	Matcher string    `json:"matcher"`
	Hooks   []handler `json:"hooks"`
}

func isOurs(raw json.RawMessage) bool {
	var h handler
	return json.Unmarshal(raw, &h) == nil && strings.HasSuffix(h.Command, hookArgs)
}

type placed struct {
	group, handler int
	changed        bool
}

func (h Home) placeHook(command string) (placed, error) {
	file, err := jsonfile.Read(h.HooksPath())
	if err != nil {
		return placed{}, err
	}
	groups, err := file.HookGroups(event)
	if err != nil {
		return placed{}, fmt.Errorf("%s: %w", h.HooksPath(), err)
	}
	p, found, err := replaceOurs(groups, command)
	if err != nil {
		return placed{}, err
	}
	if !found {
		ours, err := jsonfile.Raw(group{Matcher: "Bash", Hooks: []handler{{Type: "command", Command: command, Timeout: hookTimeout}}})
		if err != nil {
			return placed{}, err
		}
		groups = append(groups, ours)
		p = placed{group: len(groups) - 1, changed: true}
	}
	if err := file.SetHookGroups(event, groups); err != nil {
		return placed{}, err
	}
	return p, jsonfile.Write(h.HooksPath(), file)
}

func replaceOurs(groups []json.RawMessage, command string) (placed, bool, error) {
	for g, raw := range groups {
		obj, handlers, ok := jsonfile.Handlers(raw)
		if !ok {
			continue
		}
		for i, hd := range handlers {
			if !isOurs(hd) {
				continue
			}
			var before handler
			_ = json.Unmarshal(hd, &before)
			var entry jsonfile.Object
			if err := json.Unmarshal(hd, &entry); err != nil {
				return placed{}, false, err
			}
			commandRaw, err := jsonfile.Raw(command)
			if err != nil {
				return placed{}, false, err
			}
			timeoutRaw, err := jsonfile.Raw(hookTimeout)
			if err != nil {
				return placed{}, false, err
			}
			entry.Set("command", commandRaw)
			entry.Set("timeout", timeoutRaw)
			if handlers[i], err = entry.Raw(); err != nil {
				return placed{}, false, err
			}
			obj.Set("hooks", jsonfile.Array(handlers))
			if groups[g], err = obj.Raw(); err != nil {
				return placed{}, false, err
			}
			return placed{group: g, handler: i, changed: before.Command != command || before.Timeout != hookTimeout}, true, nil
		}
	}
	return placed{}, false, nil
}

func (h Home) removeHook() (bool, error) {
	file, err := jsonfile.Read(h.HooksPath())
	if err != nil {
		return false, err
	}
	groups, err := file.HookGroups(event)
	if err != nil {
		return false, fmt.Errorf("%s: %w", h.HooksPath(), err)
	}
	kept, err := jsonfile.WithoutHandlers(groups, isOurs)
	if err != nil {
		return false, err
	}
	if slices.EqualFunc(kept, groups, func(a, b json.RawMessage) bool { return string(a) == string(b) }) {
		return false, nil
	}
	if err := file.SetHookGroups(event, kept); err != nil {
		return false, err
	}
	return true, jsonfile.Write(h.HooksPath(), file)
}

func (h Home) otherShellHooksInHooksFile() ([]string, error) {
	file, err := jsonfile.Read(h.HooksPath())
	if err != nil {
		return nil, err
	}
	groups, err := file.HookGroups(event)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", h.HooksPath(), err)
	}
	var others []string
	for _, raw := range groups {
		var g group
		if json.Unmarshal(raw, &g) != nil || !matchesShell(g.Matcher) {
			continue
		}
		for _, hd := range g.Hooks {
			if hd.Command != "" && !strings.HasSuffix(hd.Command, hookArgs) {
				others = append(others, hd.Command)
			}
		}
	}
	return others, nil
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

func (h Home) trusted(config configTOML, p placed) bool {
	key := fmt.Sprintf("%s:pre_tool_use:%d:%d", h.HooksPath(), p.group, p.handler)
	return config.Hooks.State[key].TrustedHash != ""
}

func (config configTOML) otherShellHooks() []string {
	var others []string
	for _, g := range config.Hooks.PreToolUse {
		if !matchesShell(g.Matcher) {
			continue
		}
		for _, hd := range g.Hooks {
			if hd.Command != "" && !strings.HasSuffix(hd.Command, hookArgs) {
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
