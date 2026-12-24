package routing_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mvdan.cc/sh/v3/syntax"

	"github.com/QuantumFF/ibx/internal/routing"
	"github.com/QuantumFF/ibx/internal/settings"
)

func exampleSettings(t *testing.T) settings.Settings {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "ibx.toml"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := settings.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestWrittenExamplesGetTheirExpectedDecision(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "examples.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var disagreements []routing.Record
	tally, err := routing.Replay(f, exampleSettings(t), func(r routing.Record, got routing.Decision) {
		disagreements = append(disagreements, r)
		t.Errorf("%q: got %s (%s), want %s", r.Command, got.Action, got.Message, r.Expected)
	})
	if err != nil {
		t.Fatal(err)
	}
	if tally.Records < 60 {
		t.Errorf("replayed %d examples, want at least 60", tally.Records)
	}
	if tally.Agreed != tally.Records-len(disagreements) {
		t.Errorf("tally says %d of %d agreed, but %d disagreed", tally.Agreed, tally.Records, len(disagreements))
	}
}

func TestKeepLocalReasonIsTheAgentsWords(t *testing.T) {
	d := routing.Decide("IBX_LOCAL='needs the USB phone on this computer' pnpm test", exampleSettings(t))
	if d.Action != routing.KeepLocal || d.Reason != "needs the USB phone on this computer" {
		t.Errorf("got %+v", d)
	}
}

func TestKeepingAHeavyCommandLocalSaysItHoldsForThatCommandOnly(t *testing.T) {
	d := routing.Decide("IBX_LOCAL='cachyos is unreachable' pnpm test", exampleSettings(t))
	for _, want := range []string{"only this command", "leave it out of the next one", "an unreachable Machine is no reason"} {
		if !strings.Contains(d.Message, want) {
			t.Errorf("message %q lacks %q", d.Message, want)
		}
	}
	if d.Action != routing.KeepLocal {
		t.Errorf("got %+v, want it kept local", d)
	}
}

func TestKeepingALightCommandLocalSaysNothing(t *testing.T) {
	d := routing.Decide("IBX_LOCAL='needs the USB phone on this computer' ls", exampleSettings(t))
	if d.Action != routing.KeepLocal || d.Message != "" {
		t.Errorf("got %+v, want it kept local without a message", d)
	}
}

func TestMeaninglessKeepLocalValueIsExplained(t *testing.T) {
	d := routing.Decide("IBX_LOCAL=1 pnpm test", exampleSettings(t))
	if d.Action != routing.Refuse || !strings.Contains(d.Message, "IBX_LOCAL") || !strings.Contains(d.Message, "reason") {
		t.Errorf("got %+v", d)
	}
}

func TestAdviceNamesBothParts(t *testing.T) {
	d := routing.Decide("git add -A && git commit -m wip && pnpm test", exampleSettings(t))
	for _, want := range []string{"`git add`", "`pnpm test`"} {
		if !strings.Contains(d.Message, want) {
			t.Errorf("advice %q lacks %s", d.Message, want)
		}
	}
	if !strings.Contains(d.Reason, "git add") {
		t.Errorf("reason %q doesn't name git add", d.Reason)
	}
}

func TestOrdinaryLocalCommandHasNoReason(t *testing.T) {
	d := routing.Decide("ls -la", exampleSettings(t))
	if d.Action != routing.KeepLocal || d.Reason != "" || d.Message != "" {
		t.Errorf("got %+v", d)
	}
}

func words(t *testing.T, line string) []string {
	t.Helper()
	f, err := syntax.NewParser(syntax.Variant(syntax.LangPOSIX)).Parse(strings.NewReader(line), "")
	if err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	if len(f.Stmts) != 1 {
		t.Fatalf("%s: %d statements, want 1", line, len(f.Stmts))
	}
	call, ok := f.Stmts[0].Cmd.(*syntax.CallExpr)
	if !ok || len(call.Assigns) > 0 {
		t.Fatalf("%s is not one plain call", line)
	}
	var out []string
	for _, w := range call.Args {
		var b strings.Builder
		for _, part := range w.Parts {
			switch p := part.(type) {
			case *syntax.Lit:
				b.WriteString(p.Value)
			case *syntax.SglQuoted:
				b.WriteString(p.Value)
			default:
				t.Fatalf("%s: word %d is not plain", line, len(out))
			}
		}
		out = append(out, b.String())
	}
	return out
}

func TestCallIsOneQuotedIbxCallThatGivesBackTheCommand(t *testing.T) {
	for _, command := range []string{
		"pnpm test",
		"cd web && pnpm build | tail -5; echo $? `date` #done",
		"pnpm test -- --grep \"it's here\"",
		"printf 'a\\nb' > x\nwc -l x",
		"echo \"$HOME\" ~ * ? [x] {a,b} \\ ^",
	} {
		line := routing.Call(command, "claude")
		w := words(t, line)
		if w[0] != "ibx" || w[1] != "run" {
			t.Errorf("%q doesn't start with ibx run", line)
			continue
		}
		got, err := routing.ParseCall(w[2:])
		if err != nil || got != (routing.Invocation{Command: command, Agent: "claude"}) {
			t.Errorf("%q gave back %+v, %v", line, got, err)
		}
		if strings.Contains(command, "'") != strings.Contains(line, "--b64") {
			t.Errorf("%q: --b64 should appear only for a single quote", line)
		}
	}
}

func TestCallLeavesOutAnUnsafeAgentName(t *testing.T) {
	if got := routing.Call("pnpm test", "x; rm -rf /"); got != "ibx run 'pnpm test'" {
		t.Errorf("got %q", got)
	}
}

func TestPlainRunArgumentsAreTheCommand(t *testing.T) {
	got, err := routing.ParseCall([]string{"pnpm", "test"})
	if err != nil || got != (routing.Invocation{Command: "pnpm test"}) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestSandboxedCallSaysSoAndGivesItBack(t *testing.T) {
	for _, command := range []string{"pnpm test", "pnpm test -- --grep \"it's here\""} {
		line := routing.Invocation{Command: command, Agent: "codex", Sandboxed: true}.Line()
		w := words(t, line)
		if strings.Join(w[:5], " ") != "ibx run --agent codex --sandboxed" {
			t.Errorf("%q doesn't start with ibx run --agent codex --sandboxed", line)
			continue
		}
		got, err := routing.ParseCall(w[2:])
		if err != nil || got != (routing.Invocation{Command: command, Agent: "codex", Sandboxed: true}) {
			t.Errorf("%q gave back %+v, %v", line, got, err)
		}
	}
}
