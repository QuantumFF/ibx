package run

import (
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/availability"
	"github.com/QuantumFF/ibx/internal/runlog"
)

func TestTheLogExplainsOnlyCommandsOfTheSameSession(t *testing.T) {
	state, now := t.TempDir(), time.Now()
	for _, e := range []runlog.Entry{
		{Kind: runlog.KindLocal, Session: "t3code/one", Command: `git add "a b" && pnpm test`, Reason: "`git add` changes git state", Start: now},
		{Kind: runlog.KindLocal, Session: "t3code/two", Command: "pnpm test", Reason: "another's reason", Start: now},
		{Kind: runlog.KindLocal, Session: "t3code/one", Command: "pnpm test", Reason: "asked later", Start: now.Add(time.Minute)},
	} {
		if err := runlog.Append(state, e); err != nil {
			t.Fatal(err)
		}
	}
	script := `eval 'git add "a b" && pnpm test' < /dev/null`
	commands := []availability.LocalCommand{
		{Session: "t3code/one", Command: "vitest", Script: script, Started: now},
		{Session: "t3code/one", Command: "vitest", Script: script, Reason: "needs the phone", Started: now},
		{Session: "t3code/three", Command: "vitest", Script: script, Started: now},
	}
	if err := explainLocal(state, commands); err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct{ command, reason string }{
		{`git add "a b" && pnpm test`, "`git add` changes git state"},
		{`git add "a b" && pnpm test`, "needs the phone"},
		{"vitest", ""},
	} {
		if commands[i].Command != want.command || commands[i].Reason != want.reason {
			t.Errorf("command %d became %+v, want %+v", i, commands[i], want)
		}
	}
}
