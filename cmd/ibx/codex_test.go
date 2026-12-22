package main_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

type codexReply struct {
	SystemMessage      string `json:"systemMessage"`
	HookSpecificOutput struct {
		HookEventName            string `json:"hookEventName"`
		PermissionDecision       string `json:"permissionDecision"`
		PermissionDecisionReason string `json:"permissionDecisionReason"`
		AdditionalContext        string `json:"additionalContext"`
		UpdatedInput             *struct {
			Command string `json:"command"`
		} `json:"updatedInput"`
	} `json:"hookSpecificOutput"`
}

func codexMessage(t *testing.T, dir, command string) string {
	t.Helper()
	message, err := json.Marshal(map[string]any{
		"session_id":      "019b2c4e-7f3a-7c11-9d2e-5a8b1c0d4e6f",
		"turn_id":         "019b2c4e-8a10-7d42-b3c1-2f6e9d8a7b5c",
		"transcript_path": nil,
		"cwd":             dir,
		"hook_event_name": "PreToolUse",
		"model":           "gpt-5.5-codex",
		"permission_mode": "default",
		"tool_name":       "Bash",
		"tool_input":      map[string]any{"command": command},
		"tool_use_id":     "call_Qm3x8RkT2vLp9sWd",
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(message)
}

func (p *project) codexHook(dir, command string) (exit int, stdout string, reply codexReply) {
	p.t.Helper()
	cmd := p.sender.Command(p.ibx, "hook", "codex")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(codexMessage(p.t, dir, command))
	exit, stdout, stderr := run(p.t, cmd)
	if strings.TrimSpace(stdout) != "" {
		if err := json.Unmarshal([]byte(stdout), &reply); err != nil {
			p.t.Fatalf("the hook answered %q: %v\n%s", stdout, err, stderr)
		}
	}
	return exit, stdout, reply
}

func TestCodexHookRewritesAHeavyCommandIntoOneSandboxedIbxCall(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	exit, _, reply := p.codexHook(p.checkout, "pnpm test")
	out := reply.HookSpecificOutput
	if exit != 0 || out.HookEventName != "PreToolUse" || out.PermissionDecision != "allow" || out.UpdatedInput == nil {
		t.Fatalf("exit %d, reply %+v", exit, reply)
	}
	if want := "ibx run --agent codex --sandboxed 'pnpm test'"; out.UpdatedInput.Command != want {
		t.Errorf("rewritten to %q, want %q", out.UpdatedInput.Command, want)
	}
	if !strings.Contains(out.AdditionalContext, "on a Machine") {
		t.Errorf("context %q doesn't tell the agent where the command ran", out.AdditionalContext)
	}
}

func TestCodexHookSendsACommandWithASingleQuoteAsBase64(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	_, _, reply := p.codexHook(p.checkout, "pnpm test -- --grep \"it's\"")
	got := reply.HookSpecificOutput.UpdatedInput
	if got == nil || !strings.HasPrefix(got.Command, "ibx run --agent codex --sandboxed --b64 ") {
		t.Errorf("reply %+v", reply)
	}
}

func TestCodexHookLeavesALocalCommandAlone(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	exit, stdout, _ := p.codexHook(p.checkout, "ls -la")
	if exit != 0 || strings.TrimSpace(stdout) != "" {
		t.Errorf("exit %d, stdout %q, want 0 and nothing", exit, stdout)
	}
}

func TestCodexHookGivesAdviceWithoutRewriting(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	exit, _, reply := p.codexHook(p.checkout, "git commit -am wip && pnpm test")
	out := reply.HookSpecificOutput
	if exit != 0 || out.UpdatedInput != nil || out.PermissionDecision != "" {
		t.Errorf("exit %d, reply %+v", exit, reply)
	}
	if !strings.Contains(out.AdditionalContext, "`pnpm test`") {
		t.Errorf("context %q doesn't name the heavy part", out.AdditionalContext)
	}
}

func TestCodexHookSaysKeepingLocalHoldsForOneCommand(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	exit, _, reply := p.codexHook(p.checkout, "IBX_LOCAL='the Machine is unreachable' pnpm test")
	out := reply.HookSpecificOutput
	if exit != 0 || out.UpdatedInput != nil || out.PermissionDecision != "" || !strings.Contains(out.AdditionalContext, "leave it out of the next one") {
		t.Errorf("exit %d, reply %+v, want the command unchanged with context that says IBX_LOCAL held for it only", exit, reply)
	}
}

func TestCodexHookDeniesAMeaninglessKeepLocalReason(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	exit, _, reply := p.codexHook(p.checkout, "IBX_LOCAL=1 pnpm test")
	out := reply.HookSpecificOutput
	if exit != 0 || out.PermissionDecision != "deny" || !strings.Contains(out.PermissionDecisionReason, "IBX_LOCAL") {
		t.Errorf("exit %d, reply %+v", exit, reply)
	}
}

func TestCodexHookWarnsThePersonWhenRoutingFails(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	p.write(filepath.Join(p.checkout, "ibx.toml"), "not toml [")
	exit, _, reply := p.codexHook(p.checkout, "pnpm test")
	if exit != 0 || reply.HookSpecificOutput.UpdatedInput != nil || !strings.HasPrefix(reply.SystemMessage, "ibx: ") {
		t.Errorf("exit %d, reply %+v", exit, reply)
	}
}

func TestSandboxedRunThatHasToRunOnTheSenderIsHandedBack(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)
	dir := t.TempDir()
	cmd := sender.Command(ibx, "run", "--agent", "codex", "--sandboxed", "touch ran-here")
	cmd.Dir = dir
	exit, _, stderr := run(t, cmd)
	if exit != ibxFailure {
		t.Errorf("exit %d, want %d", exit, ibxFailure)
	}
	if _, err := os.Stat(filepath.Join(dir, "ran-here")); err == nil {
		t.Error("ibx ran the command on the Sender, outside the sandbox")
	}
	if !hasIBXPrefix(stderr) || !strings.Contains(stderr, "IBX_LOCAL='") || !strings.Contains(stderr, "touch ran-here") {
		t.Errorf("stderr %q doesn't tell the agent how to run it in its sandbox", stderr)
	}
}

type codexHome struct {
	p    *project
	path string
}

func newCodexHome(p *project) codexHome {
	p.t.Helper()
	c := codexHome{p: p, path: filepath.Join(p.sender.Home, ".codex")}
	p.sender.Env = append(p.sender.Env, "CODEX_HOME="+c.path)
	if err := os.MkdirAll(c.path, 0o755); err != nil {
		p.t.Fatal(err)
	}
	return c
}

func (c codexHome) read(name string) string {
	c.p.t.Helper()
	data, err := os.ReadFile(filepath.Join(c.path, name))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		c.p.t.Fatal(err)
	}
	return string(data)
}

func (c codexHome) installInTerminal(answer string) (exit int, output string) {
	c.p.t.Helper()
	cmd := c.p.sender.Command(c.p.ibx, "hook", "install", "codex")
	term := harness.StartInTerminal(c.p.t, cmd)
	if answer != "" {
		term.WaitFor(c.p.t, "[y/N]")
		term.Type(c.p.t, answer+"\n")
	}
	exit, output, err := term.Wait()
	if err != nil {
		c.p.t.Fatal(err)
	}
	return exit, strings.ReplaceAll(output, "\r\n", "\n")
}

func (c codexHome) preToolUse() []map[string]any {
	c.p.t.Helper()
	var file struct {
		Hooks map[string][]map[string]any `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(c.read("hooks.json")), &file); err != nil {
		c.p.t.Fatalf("hooks.json: %v\n%s", err, c.read("hooks.json"))
	}
	return file.Hooks["PreToolUse"]
}

func ibxHookCommands(groups []map[string]any) []string {
	var commands []string
	for _, g := range groups {
		handlers, _ := g["hooks"].([]any)
		for _, h := range handlers {
			command, _ := h.(map[string]any)["command"].(string)
			if strings.HasSuffix(command, " hook codex") {
				commands = append(commands, command)
			}
		}
	}
	return commands
}

func TestCodexInstallShowsTheExactRuleAndItsRiskAndAddsItOnlyWithConsent(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	c := newCodexHome(p)

	exit, output := c.installInTerminal("n")
	if exit != 0 {
		t.Fatalf("declining exited %d\n%s", exit, output)
	}
	for _, want := range []string{`pattern = ["ibx", "run", "--agent", "codex", "--sandboxed"]`, `decision = "allow"`, "outside Codex's sandbox", filepath.Join(c.path, "rules", "ibx.rules")} {
		if !strings.Contains(output, want) {
			t.Errorf("the question doesn't show %q:\n%s", want, output)
		}
	}
	if c.read("rules/ibx.rules") != "" || c.read("hooks.json") != "" {
		t.Fatal("declining still wrote the rule or the hook")
	}

	exit, output = c.installInTerminal("y")
	if exit != 0 {
		t.Fatalf("agreeing exited %d\n%s", exit, output)
	}
	rule := c.read("rules/ibx.rules")
	if !strings.Contains(output, strings.TrimSpace(rule)) {
		t.Errorf("the rule written differs from the one shown:\n%s\nshown:\n%s", rule, output)
	}
	if got := ibxHookCommands(c.preToolUse()); len(got) != 1 || !strings.HasPrefix(got[0], "'"+p.ibx+"'") {
		t.Errorf("hooks.json holds the ibx hook %v", got)
	}
	if !strings.Contains(output, "open /hooks") {
		t.Errorf("install doesn't tell the person to trust the hook in /hooks:\n%s", output)
	}
}

func TestCodexInstallNeedsAPersonForTheRule(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	c := newCodexHome(p)
	exit, _, stderr := p.ibxIn(p.sender.Home, "hook", "install", "codex")
	if exit != ibxFailure || !strings.Contains(stderr, "terminal") {
		t.Errorf("exit %d, stderr %q", exit, stderr)
	}
	if c.read("rules/ibx.rules") != "" || c.read("hooks.json") != "" {
		t.Error("install wrote the rule or the hook without a person agreeing")
	}
}

func TestCodexInstallKeepsOtherHooksAndWarnsAboutRewrites(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	c := newCodexHome(p)
	p.write(filepath.Join(c.path, "hooks.json"), `{"hooks": {
  "PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "/opt/rtk/rtk-rewrite", "timeout": 5}]}],
  "Stop": [{"hooks": [{"type": "command", "command": "notify-send done"}]}]
}}`)
	p.write(filepath.Join(c.path, "config.toml"), "model = \"gpt-5.5\"\n\n[[hooks.PreToolUse]]\nmatcher = \"^(Bash|apply_patch)$\"\n[[hooks.PreToolUse.hooks]]\ntype = \"command\"\ncommand = \"/usr/bin/guard\"\n")

	exit, output := c.installInTerminal("y")
	if exit != 0 {
		t.Fatalf("exited %d\n%s", exit, output)
	}
	for _, want := range []string{"/opt/rtk/rtk-rewrite", "/usr/bin/guard", "last"} {
		if !strings.Contains(output, want) {
			t.Errorf("the warning about other hooks lacks %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "notify-send") {
		t.Errorf("warned about a hook that isn't on shell commands:\n%s", output)
	}
	hooks := c.read("hooks.json")
	for _, want := range []string{"/opt/rtk/rtk-rewrite", "notify-send done"} {
		if !strings.Contains(hooks, want) {
			t.Errorf("install lost the hook %q:\n%s", want, hooks)
		}
	}
	if got := ibxHookCommands(c.preToolUse()); len(got) != 1 {
		t.Errorf("hooks.json holds %d ibx hooks", len(got))
	}

	_, output = c.installInTerminal("")
	if got := ibxHookCommands(c.preToolUse()); len(got) != 1 {
		t.Errorf("a second install left %d ibx hooks", len(got))
	}
	if strings.Contains(output, "[y/N]") {
		t.Errorf("asked again after the person agreed:\n%s", output)
	}
}

func TestCodexInstallSaysWhenTheHookWaitsForApproval(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	c := newCodexHome(p)
	c.installInTerminal("y")
	key := filepath.Join(c.path, "hooks.json") + ":pre_tool_use:0:0"
	p.write(filepath.Join(c.path, "config.toml"), "[hooks.state.\""+key+"\"]\ntrusted_hash = \"sha256:abc\"\n")

	_, output := c.installInTerminal("")
	if strings.Contains(output, "open /hooks") {
		t.Errorf("an unchanged, trusted hook was said to need approval:\n%s", output)
	}

	other := filepath.Join(p.sender.Home, "elsewhere", "ibx")
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("cp", p.ibx, other).Run(); err != nil {
		t.Fatal(err)
	}
	cmd := p.sender.Command(other, "hook", "install", "codex")
	term := harness.StartInTerminal(t, cmd)
	_, output, err := term.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "open /hooks") {
		t.Errorf("a changed hook wasn't said to need approval again:\n%s", output)
	}
}

func TestCodexRemoveTakesOutOnlyIbx(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	c := newCodexHome(p)
	p.write(filepath.Join(c.path, "hooks.json"), `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "notify-send done"}]}]}}`)
	c.installInTerminal("y")

	p.mustIBX(p.sender.Home, "hook", "remove", "codex")
	if got := ibxHookCommands(c.preToolUse()); len(got) != 0 {
		t.Errorf("remove left %v", got)
	}
	if !strings.Contains(c.read("hooks.json"), "notify-send done") {
		t.Errorf("remove lost another hook:\n%s", c.read("hooks.json"))
	}
	if c.read("rules/ibx.rules") != "" {
		t.Error("remove left the sandbox rule")
	}
}

func TestCodexAllowsTheSandboxedCallByTheRuleIbxWrites(t *testing.T) {
	t.Parallel()

	codex, err := exec.LookPath("codex")
	if err != nil {
		t.Skip("codex isn't installed")
	}
	p := routedProject(t)
	c := newCodexHome(p)
	c.installInTerminal("y")
	_, _, reply := p.codexHook(p.checkout, "pnpm test -- --grep \"it's\"")
	call := reply.HookSpecificOutput.UpdatedInput.Command
	rules := filepath.Join(c.path, "rules", "ibx.rules")

	check := func(words ...string) string {
		t.Helper()
		cmd := p.sender.Command(codex, append([]string{"execpolicy", "check", "--rules", rules}, words...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("codex execpolicy check: %v\n%s", err, out)
		}
		return string(out)
	}
	if got := check(strings.Fields(call)...); !strings.Contains(got, `"decision":"allow"`) {
		t.Errorf("Codex doesn't allow %q: %s", call, got)
	}
	if got := check("ibx", "run", "pnpm test"); strings.Contains(got, `"decision":"allow"`) {
		t.Errorf("Codex allows an ibx run that may execute on the Sender: %s", got)
	}
}
