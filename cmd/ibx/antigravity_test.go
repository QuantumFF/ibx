package main_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

type antigravityReply struct {
	Decision  string         `json:"decision"`
	Reason    string         `json:"reason"`
	Overwrite map[string]any `json:"overwrite"`
}

func antigravityArgs(commandLine string) map[string]any {
	return map[string]any{
		"CommandLine":                commandLine,
		"WaitMsBeforeAsync":          float64(5000),
		"IsDaemon":                   false,
		"BypassSandbox":              false,
		"NotificationTimeoutSeconds": float64(60),
		"toolSummary":                "Run the tests",
	}
}

func antigravityMessage(t *testing.T, cwd, tool string, args map[string]any) string {
	t.Helper()
	message, err := json.Marshal(map[string]any{
		"hookEventName":         "PreToolUse",
		"cwd":                   cwd,
		"conversationId":        "conv-1",
		"rootConversationId":    "conv-1",
		"workspacePaths":        []string{cwd},
		"transcriptPath":        filepath.Join(cwd, ".transcript.jsonl"),
		"artifactDirectoryPath": filepath.Join(cwd, ".artifacts"),
		"modelName":             "gemini-3-pro",
		"stepIdx":               19,
		"toolCall":              map[string]any{"id": "toolu_01", "name": tool, "args": args},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(message)
}

func (p *project) antigravityHook(message string) antigravityReply {
	p.t.Helper()
	cmd := p.sender.Command(p.ibx, "hook", "antigravity")
	cmd.Stdin = strings.NewReader(message)
	exit, stdout, stderr := run(p.t, cmd)
	if exit != 0 {
		p.t.Fatalf("ibx hook antigravity exited %d\n%s", exit, stderr)
	}
	var reply antigravityReply
	if err := json.Unmarshal([]byte(stdout), &reply); err != nil {
		p.t.Fatalf("ibx hook antigravity answered %q: %v", stdout, err)
	}
	return reply
}

func mergedArgs(args map[string]any, reply antigravityReply) map[string]any {
	merged := maps.Clone(args)
	maps.Copy(merged, reply.Overwrite)
	return merged
}

func TestAntigravityHeavyCommandIsMergedIntoOneIbxCall(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	args := antigravityArgs("pnpm test")
	reply := p.antigravityHook(antigravityMessage(t, p.checkout, "run_command", args))
	if reply.Decision != "allow" {
		t.Errorf("decision %q, want allow, because Antigravity CLI before 1.5.30 read an answer with only overwrite as a denial", reply.Decision)
	}
	want := antigravityArgs("ibx run --agent antigravity --sandboxed 'pnpm test'")
	if got := mergedArgs(args, reply); !reflect.DeepEqual(got, want) {
		t.Errorf("merged arguments\n got %v\nwant %v", got, want)
	}
}

func TestAntigravityLightCommandRunsUnchanged(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	args := antigravityArgs("ls -la")
	reply := p.antigravityHook(antigravityMessage(t, p.checkout, "run_command", args))
	if reply.Decision == "deny" || reply.Reason != "" {
		t.Errorf("got %+v", reply)
	}
	if got := mergedArgs(args, reply); !reflect.DeepEqual(got, args) {
		t.Errorf("merged arguments %v, want them unchanged", got)
	}
}

func TestAntigravityMixedCommandRunsUnchangedWithAdvice(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	args := antigravityArgs("git commit -am wip && pnpm test")
	reply := p.antigravityHook(antigravityMessage(t, p.checkout, "run_command", args))
	if reply.Decision != "allow" || !strings.Contains(reply.Reason, "`git commit`") || !strings.Contains(reply.Reason, "`pnpm test`") {
		t.Errorf("got %+v", reply)
	}
	if got := mergedArgs(args, reply); !reflect.DeepEqual(got, args) {
		t.Errorf("merged arguments %v, want them unchanged", got)
	}
}

func TestAntigravitySaysKeepingLocalHoldsForOneCommand(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	reply := p.antigravityHook(antigravityMessage(t, p.checkout, "run_command", antigravityArgs("IBX_LOCAL='the Machine is unreachable' pnpm test")))
	if reply.Decision != "allow" || !strings.Contains(reply.Reason, "leave it out of the next one") || reply.Overwrite != nil {
		t.Errorf("got %+v, want the command unchanged with a reason that says IBX_LOCAL held for it only", reply)
	}
}

func TestAntigravityMeaninglessKeepLocalReasonIsDenied(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	reply := p.antigravityHook(antigravityMessage(t, p.checkout, "run_command", antigravityArgs("IBX_LOCAL=1 pnpm test")))
	if reply.Decision != "deny" || !strings.Contains(reply.Reason, "IBX_LOCAL") || reply.Overwrite != nil {
		t.Errorf("got %+v", reply)
	}
}

func TestAntigravityOtherToolsPassThrough(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	args := map[string]any{"AbsolutePath": filepath.Join(p.checkout, "pnpm test")}
	if reply := p.antigravityHook(antigravityMessage(t, p.checkout, "view_file", args)); !reflect.DeepEqual(reply, antigravityReply{}) {
		t.Errorf("got %+v", reply)
	}
}

const otherAntigravityHook = `{"my-linter-hook": {"PostToolUse": [{"matcher": "run_command", "hooks": [{"type": "command", "command": "./scripts/lint.sh"}]}]}}`

type antigravityHooks map[string]map[string][]struct {
	Matcher string `json:"matcher"`
	Hooks   []struct {
		Type    string `json:"type"`
		Command string `json:"command"`
	} `json:"hooks"`
}

func (p *project) antigravityFile(name string) string {
	return filepath.Join(p.sender.Home, ".gemini", name)
}

func (p *project) readAntigravityHooks() antigravityHooks {
	p.t.Helper()
	data, err := os.ReadFile(p.antigravityFile("config/hooks.json"))
	if err != nil {
		p.t.Fatal(err)
	}
	var hooks antigravityHooks
	if err := json.Unmarshal(data, &hooks); err != nil {
		p.t.Fatalf("hooks.json %q: %v", data, err)
	}
	return hooks
}

func (p *project) installedAntigravityCommand() string {
	p.t.Helper()
	hooks := p.readAntigravityHooks()
	var commands []string
	for _, group := range hooks["ibx"]["PreToolUse"] {
		if regexp.MustCompile(group.Matcher).MatchString("run_command") {
			for _, h := range group.Hooks {
				commands = append(commands, h.Command)
			}
		}
	}
	if len(commands) != 1 {
		p.t.Fatalf("want one ibx hook for run_command, got %v", hooks)
	}
	return commands[0]
}

func TestAntigravityHookInstallsBesideOtherHooksAndRemoves(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	p.write(p.antigravityFile("config/hooks.json"), otherAntigravityHook)
	p.write(p.antigravityFile("antigravity-cli/settings.json"), `{"agentMode": "", "theme": "dark"}`)

	out := p.mustIBX(p.sender.Home, "hook", "install", "antigravity")
	if !strings.Contains(out, "~/.gemini/config/hooks.json") || !strings.Contains(out, "approve") {
		t.Errorf("install said %q; want the file it changed and what to do if Antigravity CLI asks for an approval", out)
	}
	if _, found := p.readAntigravityHooks()["my-linter-hook"]; !found {
		t.Error("install dropped the other hook")
	}

	args := antigravityArgs("pnpm test")
	cmd := p.sender.Command("sh", "-c", p.installedAntigravityCommand())
	cmd.Stdin = strings.NewReader(antigravityMessage(t, p.checkout, "run_command", args))
	exit, stdout, stderr := run(t, cmd)
	var reply antigravityReply
	if exit != 0 || json.Unmarshal([]byte(stdout), &reply) != nil {
		t.Fatalf("the installed hook exited %d with %q\n%s", exit, stdout, stderr)
	}
	if got := mergedArgs(args, reply)["CommandLine"]; got != "ibx run --agent antigravity --sandboxed 'pnpm test'" {
		t.Errorf("the installed hook made %q", got)
	}

	p.mustIBX(p.sender.Home, "hook", "remove", "antigravity")
	hooks := p.readAntigravityHooks()
	if _, found := hooks["ibx"]; found {
		t.Error("remove left the ibx hook")
	}
	if _, found := hooks["my-linter-hook"]; !found {
		t.Error("remove dropped the other hook")
	}
	if data, _ := os.ReadFile(p.antigravityFile("antigravity-cli/settings.json")); string(data) != `{"agentMode": "", "theme": "dark"}` {
		t.Errorf("with the sandbox off, settings.json changed to %s", data)
	}
}

const sandboxedAntigravitySettings = `{"agentMode": "auto", "permissions": {"allow": ["command(git)"], "deny": ["command(sudo)"]}}`

type antigravitySettings struct {
	AgentMode   string `json:"agentMode"`
	Permissions struct {
		Allow []string `json:"allow"`
		Deny  []string `json:"deny"`
	} `json:"permissions"`
}

func (p *project) readAntigravitySettings() antigravitySettings {
	p.t.Helper()
	data, err := os.ReadFile(p.antigravityFile("antigravity-cli/settings.json"))
	if err != nil {
		p.t.Fatal(err)
	}
	var s antigravitySettings
	if err := json.Unmarshal(data, &s); err != nil {
		p.t.Fatalf("settings.json %q: %v", data, err)
	}
	return s
}

func (p *project) installAntigravityInTerminal(answer string) string {
	p.t.Helper()
	term := harness.StartInTerminal(p.t, p.sender.Command(p.ibx, "hook", "install", "antigravity"))
	term.WaitFor(p.t, "[y/N]")
	term.Type(p.t, answer+"\n")
	exit, output, err := term.Wait()
	if err != nil || exit != 0 {
		p.t.Fatalf("ibx hook install antigravity exited %d: %v\n%s", exit, err, output)
	}
	return output
}

func TestAntigravitySandboxRuleIsAddedOnlyAfterAPersonAgrees(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	p.write(p.antigravityFile("antigravity-cli/settings.json"), sandboxedAntigravitySettings)

	exit, _, stderr := p.ibxIn(p.sender.Home, "hook", "install", "antigravity")
	if exit != ibxFailure || !strings.Contains(stderr, "interactive terminal") {
		t.Errorf("without a terminal, install exited %d\n%s", exit, stderr)
	}
	output := p.installAntigravityInTerminal("n")
	if !strings.Contains(output, "command(ibx run --agent antigravity --sandboxed)") || !strings.Contains(output, "outside its sandbox") {
		t.Errorf("the question didn't show the rule and its risk:\n%s", output)
	}
	if _, err := os.Stat(p.antigravityFile("config/hooks.json")); err == nil {
		t.Error("the hook was installed though the person said no")
	}
	if data, _ := os.ReadFile(p.antigravityFile("antigravity-cli/settings.json")); string(data) != sandboxedAntigravitySettings {
		t.Errorf("settings.json changed though the person said no: %s", data)
	}

	p.installAntigravityInTerminal("y")
	s := p.readAntigravitySettings()
	if !reflect.DeepEqual(s.Permissions.Allow, []string{"command(git)", "command(ibx run --agent antigravity --sandboxed)"}) || !reflect.DeepEqual(s.Permissions.Deny, []string{"command(sudo)"}) || s.AgentMode != "auto" {
		t.Errorf("settings after agreeing: %+v", s)
	}
	p.installedAntigravityCommand()

	p.mustIBX(p.sender.Home, "hook", "remove", "antigravity")
	if s := p.readAntigravitySettings(); !reflect.DeepEqual(s.Permissions.Allow, []string{"command(git)"}) {
		t.Errorf("settings after remove: %+v", s)
	}
	if _, found := p.readAntigravityHooks()["ibx"]; found {
		t.Error("remove left the ibx hook")
	}
}

func TestSandboxedAntigravityCommandForTheSenderIsHandedBack(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	p.write(p.antigravityFile("antigravity-cli/settings.json"), sandboxedAntigravitySettings)
	p.installAntigravityInTerminal("y")
	notes := filepath.Join(p.sender.Home, "notes")
	if err := os.MkdirAll(notes, 0o755); err != nil {
		t.Fatal(err)
	}

	exit, _, stderr := p.ibxIn(notes, "run", "--agent", "antigravity", "--sandboxed", "touch ran-outside-the-sandbox")
	if exit != ibxFailure || !hasIBXPrefix(stderr) || !strings.Contains(stderr, "IBX_LOCAL='") {
		t.Errorf("exit %d\n%s", exit, stderr)
	}
	if _, err := os.Stat(filepath.Join(notes, "ran-outside-the-sandbox")); err == nil {
		t.Error("ibx ran the command on the Sender, outside Antigravity CLI's sandbox")
	}

	p.mustIBX(notes, "run", "--agent", "antigravity", "touch ran-unsandboxed")
	if _, err := os.Stat(filepath.Join(notes, "ran-unsandboxed")); err != nil {
		t.Errorf("a call without --sandboxed, which the sandbox rule doesn't let out, no longer runs here: %v", err)
	}
}
