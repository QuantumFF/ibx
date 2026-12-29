package main_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type decision struct {
	Action  string `json:"action"`
	Call    string `json:"call"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

const heavyPnpmTest = "[commands.\"pnpm test\"]\nheavy = true\n"

func routedProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.mustIBX(p.checkout, "project", "on")
	p.write(filepath.Join(p.checkout, "ibx.toml"), heavyPnpmTest)
	return p
}

func (p *project) route(dir, command, agent string) decision {
	p.t.Helper()
	message, err := json.Marshal(map[string]string{"command": command, "cwd": dir, "agent": agent})
	if err != nil {
		p.t.Fatal(err)
	}
	cmd := p.sender.Command(p.ibx, "route")
	cmd.Dir = p.sender.Home
	cmd.Stdin = strings.NewReader(string(message))
	exit, stdout, stderr := run(p.t, cmd)
	if exit != 0 {
		p.t.Fatalf("ibx route exited %d\n%s", exit, stderr)
	}
	var d decision
	if err := json.Unmarshal([]byte(stdout), &d); err != nil {
		p.t.Fatalf("ibx route answered %q: %v", stdout, err)
	}
	return d
}

type loggedEntry struct {
	Kind     string `json:"kind"`
	Command  string `json:"command"`
	Checkout string `json:"checkout"`
	Agent    string `json:"agent"`
	Reason   string `json:"reason"`
}

func (p *project) logEntries() []loggedEntry {
	p.t.Helper()
	var entries []loggedEntry
	for _, line := range strings.Split(strings.TrimSpace(p.mustIBX(p.checkout, "log", "--json")), "\n") {
		if line == "" {
			continue
		}
		var e loggedEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			p.t.Fatalf("log line %q: %v", line, err)
		}
		entries = append(entries, e)
	}
	return entries
}

func TestHeavyCommandInATurnedOnProjectIsSentAsOneIbxCall(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	got := p.route(filepath.Join(p.checkout), "pnpm test", "claude")
	if got.Action != "send" || got.Call != "ibx run --agent claude 'pnpm test'" {
		t.Errorf("got %+v", got)
	}
}

func TestProjectThatIsNotTurnedOnIsNeverRouted(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.write(filepath.Join(p.checkout, "ibx.toml"), heavyPnpmTest)
	if got := p.route(p.checkout, "pnpm test", "claude"); got.Action != "local" || got.Call != "" {
		t.Errorf("got %+v", got)
	}
	p.mustIBX(p.checkout, "project", "on")
	p.mustIBX(p.checkout, "project", "off")
	if got := p.route(p.checkout, "pnpm test", "claude"); got.Action != "local" {
		t.Errorf("after project off, got %+v", got)
	}
}

func TestCommandOutsideAnyCheckoutStaysLocal(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	if got := p.route(p.sender.Home, "pnpm test", "claude"); got.Action != "local" {
		t.Errorf("got %+v", got)
	}
}

func TestRoutingCanBeTurnedOffAndOnForEverything(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	if out := p.mustIBX(p.checkout, "routing", "status"); out != "Routing is on\n" {
		t.Errorf("status before: %q", out)
	}
	p.mustIBX(p.checkout, "routing", "off")
	if out := p.mustIBX(p.checkout, "routing", "status"); out != "Routing is off\n" {
		t.Errorf("status after off: %q", out)
	}
	if got := p.route(p.checkout, "pnpm test", "claude"); got.Action != "local" {
		t.Errorf("with Routing off, got %+v", got)
	}
	p.mustIBX(p.checkout, "routing", "on")
	if got := p.route(p.checkout, "pnpm test", "claude"); got.Action != "send" {
		t.Errorf("with Routing on again, got %+v", got)
	}
}

func TestKeptLocalReasonGoesIntoTheLog(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	command := "IBX_LOCAL='needs the phone plugged into this computer' pnpm test"
	got := p.route(p.checkout, command, "codex")
	if got.Action != "local" || got.Call != "" {
		t.Errorf("got %+v", got)
	}
	want := loggedEntry{Kind: "local", Command: command, Checkout: "~/src/shop", Agent: "codex", Reason: "needs the phone plugged into this computer"}
	entries := p.logEntries()
	if len(entries) != 1 {
		t.Fatalf("got %d log entries, want 1: %+v", len(entries), entries)
	}
	entries[0].Checkout = strings.Replace(entries[0].Checkout, p.sender.Home, "~", 1)
	if entries[0] != want {
		t.Errorf("got %+v, want %+v", entries[0], want)
	}
}

func TestMixedCommandGetsAdviceAndALogEntry(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	got := p.route(p.checkout, "git commit -am wip && pnpm test", "claude")
	if got.Action != "advice" || got.Call != "" || !strings.Contains(got.Message, "`git commit`") || !strings.Contains(got.Message, "`pnpm test`") {
		t.Errorf("got %+v", got)
	}
	entries := p.logEntries()
	if len(entries) != 1 || entries[0].Kind != "local" || !strings.Contains(entries[0].Reason, "git commit") {
		t.Errorf("got log %+v", entries)
	}
}

func TestOrdinaryCommandsLeaveTheLogAlone(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	p.route(p.checkout, "ls -la", "claude")
	p.route(p.checkout, "pnpm test", "claude")
	if entries := p.logEntries(); len(entries) != 0 {
		t.Errorf("got log %+v", entries)
	}
}

func TestMeaninglessKeepLocalValueIsRefusedWithAnExplanation(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	got := p.route(p.checkout, "IBX_LOCAL=1 pnpm test", "claude")
	if got.Action != "refuse" || !strings.Contains(got.Message, "IBX_LOCAL=1 gives no reason") {
		t.Errorf("got %+v", got)
	}
}

func TestHeavyScriptOnDiskIsLoggedAndSentOnceTheProjectNamesIt(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	script := "#!/usr/bin/env bash\npnpm test\n"
	p.write(filepath.Join(p.checkout, ".gitignore"), "/scratch/\n")
	for _, folder := range []string{"scripts", "scratch"} {
		p.write(filepath.Join(p.checkout, folder, "check"), script)
	}
	p.write(filepath.Join(p.sender.Home, "check"), script)
	for command, want := range map[string]string{
		"bash scripts/check":                            "heavy = true",
		"bash scratch/check":                            "doesn't copy",
		"bash " + filepath.Join(p.sender.Home, "check"): "doesn't copy",
	} {
		if got := p.route(p.checkout, command, "claude"); got.Action != "advice" || !strings.Contains(got.Message, want) {
			t.Errorf("%q: got %+v, want advice with %q", command, got, want)
		}
	}
	if entries := p.logEntries(); len(entries) != 3 {
		t.Errorf("got %d log entries, want 3: %+v", len(entries), entries)
	}
	p.write(filepath.Join(p.checkout, "ibx.toml"), heavyPnpmTest+"[commands.\"scripts/check\"]\nheavy = true\n")
	if got := p.route(p.checkout, "bash ./scripts/check", "claude"); got.Action != "send" {
		t.Errorf("named in ibx.toml: got %+v, want it sent", got)
	}
}

func TestABrokenPoolFileDoesNotStopRouting(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	p.write(filepath.Join(p.sender.Home, ".config", "ibx-dev", "machines.json"), "not json")
	if got := p.route(p.checkout, "pnpm test", "claude"); got.Action != "send" {
		t.Errorf("got %+v, want it sent", got)
	}
}

func TestReplayReadsARecordingFromOutsideTheRepository(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	outside := t.TempDir()
	settingsFile := filepath.Join(outside, "replay.toml")
	recording := filepath.Join(outside, "recording.jsonl")
	write(t, outside, "replay.toml", heavyPnpmTest)
	write(t, outside, "recording.jsonl", strings.Join([]string{
		`{"command": "pnpm test", "expected": "send"}`,
		`{"command": "git push && pnpm test", "expected": "advice"}`,
		`{"command": "ls", "expected": "send"}`,
		`not json`,
	}, "\n")+"\n")
	out := p.mustIBX(p.sender.Home, "routing", "replay", "--settings", settingsFile, recording)
	for _, want := range []string{"records 3\n", "agreed 2 (66.7%)\n", "send      local     1\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "ls") {
		t.Errorf("replay printed a recorded command without --show:\n%s", out)
	}
}

func TestReplayReadsClaudeCodeTranscriptsJudgedByTheBashVersion(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	outside := t.TempDir()
	write(t, outside, "replay.toml", heavyPnpmTest)
	session := filepath.Join(outside, "projects", "-home-u-src-shop")
	if err := os.MkdirAll(session, 0o755); err != nil {
		t.Fatal(err)
	}
	use := func(id, command string) string {
		b, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
			map[string]any{"type": "tool_use", "id": id, "name": "Bash", "input": map[string]any{"command": command}},
		}}})
		return string(b)
	}
	hook := func(id, text string) string {
		b, _ := json.Marshal(map[string]any{"type": "attachment", "attachment": map[string]any{"type": "hook_additional_context", "toolUseID": id, "content": []string{text}}})
		return string(b)
	}
	write(t, session, "a.jsonl", strings.Join([]string{
		use("1", "pnpm test"),
		hook("1", "This command ran on the machine `box` through `ibx`, against a copy of this checkout."),
		use("2", "git push && pnpm test"),
		hook("2", "This whole command ran on this machine, not on `box`, because it contains `git push`."),
		use("3", "ls"),
	}, "\n")+"\n")
	write(t, session, "b.jsonl", use("4", "pnpm test")+"\n")
	out := p.mustIBX(p.sender.Home, "routing", "replay", "--settings", filepath.Join(outside, "replay.toml"), filepath.Join(outside, "projects"))
	if !strings.Contains(out, "records 3\n") || !strings.Contains(out, "agreed 3 (100.0%)\n") {
		t.Errorf("got\n%s", out)
	}
}

func TestSentCallGivesTheSameResultAsTheCommand(t *testing.T) {
	t.Parallel()

	p := routedProject(t)
	p.write(filepath.Join(p.checkout, "ibx.toml"), "[commands.printf]\nheavy = true\n")
	command := `printf '%s|%s\n' "it's" "$((6*7))"; echo "to stderr" >&2; exit 3`
	call := p.route(p.checkout, command, "claude").Call
	if !strings.HasPrefix(call, "ibx run --agent claude --b64 ") {
		t.Fatalf("got call %q", call)
	}
	cmd := p.sender.Command("bash", "-c", call)
	cmd.Dir = t.TempDir()
	cmd.Env = append(cmd.Env, "PATH="+filepath.Dir(p.ibx)+string(os.PathListSeparator)+os.Getenv("PATH"))
	exit, stdout, stderr := run(t, cmd)
	if exit != 3 || stdout != "it's|42\n" || !strings.Contains(stderr, "to stderr\n") {
		t.Errorf("%s gave exit %d, stdout %q, stderr %q", call, exit, stdout, stderr)
	}
}
