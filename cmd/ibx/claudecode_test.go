package main_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

type claudeCodeReply struct {
	HookSpecificOutput struct {
		HookEventName            string         `json:"hookEventName"`
		PermissionDecision       string         `json:"permissionDecision"`
		PermissionDecisionReason string         `json:"permissionDecisionReason"`
		UpdatedInput             map[string]any `json:"updatedInput"`
		AdditionalContext        string         `json:"additionalContext"`
	} `json:"hookSpecificOutput"`
}

func claudeCodeMessage(t *testing.T, cwd string, toolInput map[string]any) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"session_id":      "abc123",
		"prompt_id":       "550e8400-e29b-41d4-a716-446655440000",
		"transcript_path": "/home/user/.claude/projects/x/transcript.jsonl",
		"cwd":             cwd,
		"permission_mode": "default",
		"hook_event_name": "PreToolUse",
		"tool_name":       "Bash",
		"tool_input":      toolInput,
		"tool_use_id":     "toolu_01ABC123",
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (p *project) claudeCodeHook(message string) (raw string, reply claudeCodeReply) {
	p.t.Helper()
	cmd := p.sender.Command(p.ibx, "hook", "claude-code")
	cmd.Dir = p.sender.Home
	cmd.Stdin = strings.NewReader(message)
	exit, stdout, stderr := run(p.t, cmd)
	if exit != 0 {
		p.t.Fatalf("ibx hook claude-code exited %d\n%s", exit, stderr)
	}
	if strings.TrimSpace(stdout) == "" {
		return "", reply
	}
	if err := json.Unmarshal([]byte(stdout), &reply); err != nil {
		p.t.Fatalf("ibx hook claude-code answered %q: %v", stdout, err)
	}
	return stdout, reply
}

func TestClaudeCodeHookReplacesASentCommandKeepingTheOtherFields(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	input := map[string]any{
		"command":                   "pnpm test",
		"description":               "Run test suite",
		"timeout":                   float64(120000),
		"run_in_background":         true,
		"dangerouslyDisableSandbox": true,
	}
	_, reply := p.claudeCodeHook(claudeCodeMessage(t, p.checkout, input))
	out := reply.HookSpecificOutput
	want := map[string]any{
		"command":                   "ibx run --agent claude-code 'pnpm test'",
		"description":               "Run test suite",
		"timeout":                   float64(120000),
		"run_in_background":         true,
		"dangerouslyDisableSandbox": true,
	}
	if out.HookEventName != "PreToolUse" || out.PermissionDecision != "" {
		t.Errorf("got %+v", out)
	}
	if len(out.UpdatedInput) != len(want) {
		t.Errorf("updatedInput %v, want %v", out.UpdatedInput, want)
	}
	for k, v := range want {
		if out.UpdatedInput[k] != v {
			t.Errorf("updatedInput[%s] = %v, want %v", k, out.UpdatedInput[k], v)
		}
	}
	if !strings.Contains(out.AdditionalContext, "Machine") || !strings.Contains(out.AdditionalContext, "IBX_LOCAL") {
		t.Errorf("additionalContext %q", out.AdditionalContext)
	}
}

func TestClaudeCodeHookLeavesALocalCommandAlone(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	for _, command := range []string{"ls -la", "IBX_LOCAL='needs the phone plugged into this computer' ls"} {
		raw, _ := p.claudeCodeHook(claudeCodeMessage(t, p.checkout, map[string]any{"command": command, "description": "x"}))
		if raw != "" {
			t.Errorf("%s: got reply %s, want none", command, raw)
		}
	}
	if entries := p.logEntries(); len(entries) != 1 || entries[0].Agent != "claude-code" {
		t.Errorf("got log %+v", entries)
	}
}

func TestClaudeCodeHookSaysKeepingLocalHoldsForOneCommand(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	_, reply := p.claudeCodeHook(claudeCodeMessage(t, p.checkout, map[string]any{"command": "IBX_LOCAL='the desktop is overloaded' pnpm test"}))
	out := reply.HookSpecificOutput
	if out.UpdatedInput != nil || out.PermissionDecision != "" || !strings.Contains(out.AdditionalContext, "leave it out of the next one") {
		t.Errorf("got %+v, want the command unchanged with context that says IBX_LOCAL held for it only", out)
	}
}

func TestClaudeCodeHookAdvisesSplittingAMixedCommand(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	_, reply := p.claudeCodeHook(claudeCodeMessage(t, p.checkout, map[string]any{"command": "pnpm test && gh pr create"}))
	out := reply.HookSpecificOutput
	if out.UpdatedInput != nil || out.PermissionDecision != "" || !strings.Contains(out.AdditionalContext, "`gh`") || !strings.Contains(out.AdditionalContext, "`pnpm test`") {
		t.Errorf("got %+v", out)
	}
}

func TestClaudeCodeHookSplitsAGitCommandOnlyWithoutASandbox(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	message := claudeCodeMessage(t, p.checkout, map[string]any{"command": "git commit -am wip && pnpm test"})
	_, reply := p.claudeCodeHook(message)
	out := reply.HookSpecificOutput
	if want := "git commit -am wip && ibx run --agent claude-code 'pnpm test'"; out.UpdatedInput["command"] != want || out.PermissionDecision != "" {
		t.Errorf("got %+v, want the command %s", out, want)
	}
	p.write(filepath.Join(p.checkout, ".claude", "settings.local.json"), `{"sandbox": {"enabled": true, "excludedCommands": ["ibx run *"]}}`)
	_, reply = p.claudeCodeHook(message)
	out = reply.HookSpecificOutput
	if out.UpdatedInput != nil || !strings.Contains(out.AdditionalContext, "`git commit`") {
		t.Errorf("with the sandbox on, got %+v, want advice", out)
	}
}

func TestClaudeCodeHookDeniesAMeaninglessKeepLocalReason(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	_, reply := p.claudeCodeHook(claudeCodeMessage(t, p.checkout, map[string]any{"command": "IBX_LOCAL=1 pnpm test"}))
	out := reply.HookSpecificOutput
	if out.PermissionDecision != "deny" || !strings.Contains(out.PermissionDecisionReason, "IBX_LOCAL=1 gives no reason") || out.UpdatedInput != nil {
		t.Errorf("got %+v", out)
	}
}

func TestClaudeCodeHookIgnoresOtherTools(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	message := strings.Replace(claudeCodeMessage(t, p.checkout, map[string]any{"command": "pnpm test"}), `"tool_name":"Bash"`, `"tool_name":"Read"`, 1)
	if raw, _ := p.claudeCodeHook(message); raw != "" {
		t.Errorf("got reply %s, want none", raw)
	}
}

func TestClaudeCodeSentCommandGivesTheSameResultOnAMachine(t *testing.T) {
	t.Parallel()

	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)
	p := &project{t: t, sender: sender, ibx: harness.BuildIBX(t, "")}
	sender.AddMachine(t, p.ibx, m)
	p.checkout = sender.NewCheckout(t, map[string]string{"ibx.toml": "[commands.printf]\nheavy = true\n", "words.txt": "it's\n"})
	p.mustIBX(p.checkout, "project", "on")
	command := `printf '%s|%s\n' "$(cat words.txt)" "$((6*7))" | tr a-z A-Z; echo "to stderr" >&2; exit 3`
	_, reply := p.claudeCodeHook(claudeCodeMessage(t, p.checkout, map[string]any{"command": command}))
	call, _ := reply.HookSpecificOutput.UpdatedInput["command"].(string)
	if !strings.HasPrefix(call, "ibx run --agent claude-code ") {
		t.Fatalf("got call %q", call)
	}
	results := make([][3]any, 0, 2)
	for _, line := range []string{command, call} {
		cmd := sender.Command("bash", "-c", line)
		cmd.Dir = p.checkout
		for i, kv := range cmd.Env {
			if path, ok := strings.CutPrefix(kv, "PATH="); ok {
				cmd.Env[i] = "PATH=" + filepath.Dir(p.ibx) + string(os.PathListSeparator) + path
			}
		}
		exit, stdout, stderr := run(t, cmd)
		results = append(results, [3]any{exit, stdout, stderr})
	}
	if results[0] != results[1] {
		t.Errorf("original gave %q, %s gave %q", results[0], call, results[1])
	}
	if entries := p.logEntries(); len(entries) != 1 || entries[0].Kind != "run" || entries[0].Agent != "claude-code" {
		t.Errorf("got log %+v", entries)
	}
}

const claudeCodeSettings = `{
  "model": "opus",
  "permissions": {
    "allow": ["Bash(git status)"]
  },
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [{"type": "command", "command": "guard.sh && echo <ok>", "timeout": 10}]
      }
    ],
    "Stop": [{"hooks": [{"type": "command", "command": "notify-send done"}]}]
  },
  "statusLine": {"type": "command", "command": "status.sh"}
}
`

func (p *project) claudeCodeSettingsFile() string {
	return filepath.Join(p.sender.Home, ".claude", "settings.json")
}

func (p *project) readClaudeCodeSettings() map[string]any {
	p.t.Helper()
	data, err := os.ReadFile(p.claudeCodeSettingsFile())
	if err != nil {
		p.t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(data, &s); err != nil {
		p.t.Fatalf("settings.json no longer parses: %v\n%s", err, data)
	}
	return s
}

func preToolUseCommands(s map[string]any) []string {
	var commands []string
	hooks, _ := s["hooks"].(map[string]any)
	groups, _ := hooks["PreToolUse"].([]any)
	for _, g := range groups {
		group, _ := g.(map[string]any)
		handlers, _ := group["hooks"].([]any)
		for _, h := range handlers {
			handler, _ := h.(map[string]any)
			command, _ := handler["command"].(string)
			commands = append(commands, group["matcher"].(string)+": "+command)
		}
	}
	return commands
}

func TestClaudeCodeHookInstallsBesideOtherHooksAndRemovesCleanly(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.write(p.claudeCodeSettingsFile(), claudeCodeSettings)

	p.mustIBX(p.sender.Home, "hook", "install", "claude-code")
	p.mustIBX(p.sender.Home, "hook", "install", "claude-code")
	s := p.readClaudeCodeSettings()
	got := preToolUseCommands(s)
	want := []string{"Bash: guard.sh && echo <ok>", "Bash: '" + p.ibx + "' hook claude-code"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("PreToolUse hooks after installing twice:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if s["model"] != "opus" || s["statusLine"] == nil || s["hooks"].(map[string]any)["Stop"] == nil {
		t.Errorf("install disturbed other settings: %v", s)
	}
	data, _ := os.ReadFile(p.claudeCodeSettingsFile())
	if !strings.Contains(string(data), "guard.sh && echo <ok>") || strings.Index(string(data), `"model"`) > strings.Index(string(data), `"statusLine"`) {
		t.Errorf("install rewrote other settings instead of keeping them as written:\n%s", data)
	}

	p.mustIBX(p.sender.Home, "hook", "remove", "claude-code")
	var before, after map[string]any
	if err := json.Unmarshal([]byte(claudeCodeSettings), &before); err != nil {
		t.Fatal(err)
	}
	after = p.readClaudeCodeSettings()
	b, _ := json.Marshal(before)
	a, _ := json.Marshal(after)
	if string(a) != string(b) {
		t.Errorf("after remove got\n%s\nwant\n%s", a, b)
	}
}

func TestClaudeCodeHookInstallsIntoAFreshHome(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	out := p.mustIBX(p.sender.Home, "hook", "install", "claude-code")
	if got := preToolUseCommands(p.readClaudeCodeSettings()); len(got) != 1 {
		t.Errorf("got %v", got)
	}
	if !strings.Contains(out, "PATH") {
		t.Errorf("install didn't say that ibx isn't on PATH:\n%s", out)
	}
	p.mustIBX(p.sender.Home, "hook", "remove", "claude-code")
	if got := p.readClaudeCodeSettings(); len(got) != 0 {
		t.Errorf("after remove got %v", got)
	}
}

func TestClaudeCodeHookInstallLeavesBrokenSettingsAlone(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.write(p.claudeCodeSettingsFile(), "{ not json")
	exit, _, stderr := p.ibxIn(p.sender.Home, "hook", "install", "claude-code")
	data, _ := os.ReadFile(p.claudeCodeSettingsFile())
	if exit != ibxFailure || !hasIBXPrefix(stderr) || string(data) != "{ not json" {
		t.Errorf("exit %d, stderr %q, file %q", exit, stderr, data)
	}
}

func TestClaudeCodeHookInstallNamesTheApprovalsClaudeCodeNeeds(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.write(p.claudeCodeSettingsFile(), `{"sandbox": {"enabled": true}, "disableAllHooks": true}`)
	out := p.mustIBX(p.sender.Home, "hook", "install", "claude-code")
	for _, want := range []string{"Bash(ibx run *)", "permissions.allow", "sandbox.excludedCommands", `"ibx run *"`, "disableAllHooks"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}

	p.write(p.claudeCodeSettingsFile(), `{"permissions": {"allow": ["Bash(ibx run *)"]}, "sandbox": {"enabled": true, "excludedCommands": ["ibx run *"]}}`)
	out = p.mustIBX(p.sender.Home, "hook", "install", "claude-code")
	for _, unwanted := range []string{"permissions.allow", "sandbox", "disableAllHooks"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("output names %q though nothing is missing:\n%s", unwanted, out)
		}
	}
}
