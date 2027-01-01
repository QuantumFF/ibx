package routing_test

import (
	"os"
	"path/filepath"
	"slices"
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
	d := routing.Decide("IBX_LOCAL='needs the USB phone on this computer' pnpm test", exampleSettings(t), routing.Place{})
	if d.Action != routing.KeepLocal || d.Reason != "needs the USB phone on this computer" {
		t.Errorf("got %+v", d)
	}
}

func TestKeepingAHeavyCommandLocalSaysItHoldsForThatCommandOnly(t *testing.T) {
	d := routing.Decide("IBX_LOCAL='the desktop is overloaded' pnpm test", exampleSettings(t), routing.Place{})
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
	d := routing.Decide("IBX_LOCAL='needs the USB phone on this computer' ls", exampleSettings(t), routing.Place{})
	if d.Action != routing.KeepLocal || d.Message != "" {
		t.Errorf("got %+v, want it kept local without a message", d)
	}
}

func TestMeaninglessKeepLocalValueIsExplained(t *testing.T) {
	d := routing.Decide("IBX_LOCAL=1 pnpm test", exampleSettings(t), routing.Place{})
	if d.Action != routing.Refuse || !strings.Contains(d.Message, "IBX_LOCAL") || !strings.Contains(d.Message, "reason") {
		t.Errorf("got %+v", d)
	}
}

func TestAdviceNamesBothParts(t *testing.T) {
	d := routing.Decide("git add -A && git commit -m wip && pnpm test", exampleSettings(t), routing.Place{OnlyWholeCalls: true})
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
	d := routing.Decide("ls -la", exampleSettings(t), routing.Place{})
	if d.Action != routing.KeepLocal || d.Reason != "" || d.Message != "" {
		t.Errorf("got %+v", d)
	}
}

func onDisk(files map[string]string, copied ...string) routing.Place {
	return routing.Place{
		Dir:      "/src/shop",
		Machines: []string{"cachyos"},
		Read:     func(path string) (string, bool) { text, found := files[path]; return text, found },
		Copied:   func(path string) bool { return slices.Contains(copied, path) },
	}
}

func TestScriptOnDiskWithHeavyWorkStaysHereWithAdvice(t *testing.T) {
	place := onDisk(map[string]string{
		"/src/shop/scripts/check":  "#!/usr/bin/env bash\nset -e\npnpm test\n",
		"/src/shop/web/check.sh":   "pnpm test\n",
		"/src/shop/outer.sh":       "#!/bin/sh\n./scripts/check\n",
		"/src/shop/loop.sh":        "bash loop.sh\nbash loop.sh\n",
		"/src/shop/tool.py":        "#!/usr/bin/env python3\npnpm test\n",
		"/src/shop/through-ibx.sh": "ibx run pnpm test\n",
		"/src/shop/release.sh":     "git push\n",
		"/src/shop/known.sh":       "pnpm test\n",
		"/src/shop/emulator.sh":    "pnpm build\n",
		"/tmp/check.sh":            "pnpm test\n",
		"/tmp/tidy.sh":             "ls\n",
	}, "/src/shop/scripts/check", "/src/shop/web/check.sh", "/src/shop/outer.sh")
	s := exampleSettings(t)
	s.Commands["known.sh"] = settings.Command{Heavy: true}
	s.Commands["emulator.sh"] = settings.Command{Heavy: false}
	for command, want := range map[string]routing.Action{
		"scripts/check": routing.KeepLocalWithAdvice,
		"timeout 60 bash -x scripts/check | tail": routing.KeepLocalWithAdvice,
		"/src/shop/scripts/check":                 routing.KeepLocalWithAdvice,
		"source scripts/check":                    routing.KeepLocalWithAdvice,
		"cd web && bash check.sh":                 routing.KeepLocalWithAdvice,
		"bash outer.sh":                           routing.KeepLocalWithAdvice,
		"bash /tmp/check.sh":                      routing.KeepLocalWithAdvice,
		"pnpm build && bash /tmp/check.sh":        routing.KeepLocalWithAdvice,
		"pnpm build && scripts/check":             routing.Send,
		"pnpm build && bash release.sh":           routing.Send,
		"bash known.sh":                           routing.Send,
		"source known.sh":                         routing.Send,
		"bash -euo pipefail known.sh":             routing.Send,
		". ./emulator.sh":                         routing.KeepLocal,
		"\"$BIN/shellcheck\" scripts/check":       routing.KeepLocal,
		"bash -n scripts/check":                   routing.KeepLocal,
		"pnpm build && make-script > /tmp/check.sh && bash /tmp/check.sh": routing.Send,
		"./known.sh --fast":                               routing.Send,
		"bash ./emulator.sh":                              routing.KeepLocal,
		"(cd web); bash check.sh":                         routing.KeepLocal,
		"cd \"$DIR\" && bash check.sh":                    routing.KeepLocal,
		"bash loop.sh":                                    routing.KeepLocal,
		"bash through-ibx.sh":                             routing.KeepLocal,
		"./tool.py":                                       routing.KeepLocal,
		"cat scripts/check":                               routing.KeepLocal,
		"bash missing.sh":                                 routing.KeepLocal,
		"bash /tmp/tidy.sh":                               routing.KeepLocal,
		"D=web; cd $D && bash check.sh":                   routing.KeepLocalWithAdvice,
		"$PWD/scripts/check":                              routing.KeepLocalWithAdvice,
		"for d in api web; do cd $d; bash check.sh; done": routing.KeepLocal,
		"S=/tmp/check.sh; make-script > $S; bash $S && pnpm build": routing.Send,
		"S=/tmp/check.sh; bash $S":                                 routing.KeepLocalWithAdvice,
		"IBX_LOCAL='needs the USB phone' bash outer.sh":            routing.KeepLocal,
		"IBX_LOCAL='needs the USB phone' ./known.sh":               routing.KeepLocal,
		"IBX_LOCAL='cachyos is unreachable' ./known.sh":            routing.Refuse,
	} {
		d := routing.Decide(command, s, place)
		if d.Action != want {
			t.Errorf("%q: got %+v, want %s", command, d, want)
		}
	}
}

func TestAdviceAboutAScriptSaysHowToSendIt(t *testing.T) {
	place := onDisk(map[string]string{
		"/tmp/check.sh":           "pnpm test\n",
		"/src/shop/scripts/check": "pnpm test\n",
	}, "/src/shop/scripts/check")
	for command, wants := range map[string][]string{
		"bash /tmp/check.sh":   {"`/tmp/check.sh` runs `pnpm test`", "doesn't copy", "write its text in the command"},
		"bash ./scripts/check": {"`./scripts/check` runs `pnpm test`", "give `scripts/check` heavy = true", "ibx.toml"},
	} {
		d := routing.Decide(command, exampleSettings(t), place)
		for _, want := range wants {
			if !strings.Contains(d.Message, want) {
				t.Errorf("%q: message %q lacks %q", command, d.Message, want)
			}
		}
		if !strings.Contains(d.Reason, "pnpm test") {
			t.Errorf("%q: reason %q doesn't say what the script runs", command, d.Reason)
		}
	}
}

func TestUnreachableMachineIsNoReasonToKeepACommandLocal(t *testing.T) {
	for reason, want := range map[string]routing.Action{
		"cachyos is unreachable":                                         routing.Refuse,
		"cachyos is unreachable over SSH":                                routing.Refuse,
		"ibx machines unreachable":                                       routing.Refuse,
		"offload machines unavailable":                                   routing.Refuse,
		"the network link to the desktop is dropping":                    routing.Refuse,
		"no ibx Machine is available: laptop on battery":                 routing.Refuse,
		"can't reach the remote host":                                    routing.Refuse,
		"the Machine is offline":                                         routing.Refuse,
		"needs the local Docker daemon":                                  routing.KeepLocal,
		"uses the test database, unreachable from other machines":        routing.KeepLocal,
		"needs a browser that is unavailable on the Machines":            routing.KeepLocal,
		"checks what the page says when the API is unreachable":          routing.KeepLocal,
		"the Machines can't reach the database on localhost":             routing.KeepLocal,
		"the local database isn't reachable by other machines":           routing.KeepLocal,
		"tests offline mode of the network layer":                        routing.KeepLocal,
		"needs the server on this host, unavailable elsewhere":           routing.KeepLocal,
		"uses a service on the host unreachable from the other Machines": routing.KeepLocal,
		"the database on this host isn't reachable by other machines":    routing.KeepLocal,
		"the emulator on this host is unavailable on the Machines":       routing.KeepLocal,
		"the connection to the phone is unavailable on Machines":         routing.KeepLocal,
		"checks what the page says when the network is down":             routing.KeepLocal,
		"checks what status prints when a Machine is offline":            routing.KeepLocal,
		"needs a login that the host has, unavailable elsewhere":         routing.KeepLocal,
		"cachyos can't be reached":                                       routing.Refuse,
		"the Machine cannot be reached":                                  routing.Refuse,
		"the desktop (cachyos) is offline":                               routing.Refuse,
		"cachyos went offline":                                           routing.Refuse,
		"single test file while no machine is available":                 routing.Refuse,
		"typecheck while cachyos is unreachable":                         routing.Refuse,
		"cachyos is unreachable from here":                               routing.Refuse,
		"the Machine is unreachable from this computer":                  routing.Refuse,
		"cachyos is offline for now":                                     routing.Refuse,
		"cachyos keeps dropping SSH":                                     routing.Refuse,
		"compares two checkouts that exist only here":                    routing.KeepLocal,
	} {
		d := routing.Decide("IBX_LOCAL=\""+reason+"\" pnpm test", exampleSettings(t), onDisk(nil))
		if d.Action != want {
			t.Errorf("%q: got %s, want %s", reason, d.Action, want)
		}
		if want == routing.Refuse && !strings.Contains(d.Message, "by itself when no other Machine is reachable") {
			t.Errorf("%q: message %q doesn't say what ibx does instead", reason, d.Message)
		}
	}
	d := routing.Decide("IBX_LOCAL='cachyos is unreachable' ls", exampleSettings(t), onDisk(nil))
	if d.Action != routing.KeepLocal {
		t.Errorf("light command: got %+v, want it kept local", d)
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

func TestAnInstructionAloneIsNoReasonToKeepACommandLocal(t *testing.T) {
	for reason, want := range map[string]routing.Action{
		"the task says to run commands locally":                                   routing.Refuse,
		"the task says to run locally":                                            routing.Refuse,
		"task says to run on this machine":                                        routing.Refuse,
		"the task requires the whole suite on this machine":                       routing.Refuse,
		"coordinator asked for this merge to be worked on this machine":           routing.Refuse,
		"the lead agent asked for commands to run on this machine":                routing.Refuse,
		"the brief of this task says to run its tests on this computer":           routing.Refuse,
		"brief: run on this machine":                                              routing.Refuse,
		"the brief asks for this machine":                                         routing.Refuse,
		"the task says to run commands locally, not on another machine":           routing.Refuse,
		"the task says this must run locally":                                     routing.Refuse,
		"the task says to run locally, not through ibx":                           routing.Refuse,
		"the instructions say local only":                                         routing.Refuse,
		"told to run here":                                                        routing.Refuse,
		"my person asked to run this here":                                        routing.KeepLocal,
		"the user asked for this machine":                                         routing.KeepLocal,
		"the task says to run it on this computer because it needs the USB phone": routing.KeepLocal,
		"the task measures this computer":                                         routing.KeepLocal,
		"the brief asks for timings of this machine":                              routing.KeepLocal,
		"the main test requires this machine":                                     routing.KeepLocal,
	} {
		d := routing.Decide("IBX_LOCAL=\""+reason+"\" pnpm test", exampleSettings(t), onDisk(nil))
		if d.Action != want {
			t.Errorf("%q: got %s, want %s", reason, d.Action, want)
		}
		if want == routing.Refuse && !strings.Contains(d.Message, "If your person asked for it to run here, say that") {
			t.Errorf("%q: message %q doesn't say what counts", reason, d.Message)
		}
	}
	for _, command := range []string{"ls", "git add -A && pnpm test"} {
		d := routing.Decide("IBX_LOCAL='the task says to run locally'; "+command, exampleSettings(t), onDisk(nil))
		if d.Action != routing.KeepLocal {
			t.Errorf("%q stays local anyway: got %+v", command, d)
		}
	}
}

func TestCallNamesAnotherCheckoutAndGivesItBack(t *testing.T) {
	for _, checkout := range []string{"/src/shop-fix", "/src/it's here"} {
		inv := routing.Invocation{Command: "cd /x && printf 'a'", Checkout: checkout, Agent: "codex", Sandboxed: true}
		w := words(t, inv.Line())
		if strings.Join(w[:6], " ") != "ibx run --agent codex --sandboxed --checkout" {
			t.Errorf("%q doesn't start as the sandbox rules expect", inv.Line())
			continue
		}
		if got, err := routing.ParseCall(w[2:]); err != nil || got != inv {
			t.Errorf("%q gave back %+v, %v", inv.Line(), got, err)
		}
	}
}
