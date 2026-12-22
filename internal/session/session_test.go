package session_test

import (
	"testing"

	"github.com/QuantumFF/ibx/internal/session"
)

func TestAT3CodeThreadWinsOverTheAgentsOwnSession(t *testing.T) {
	env := map[string]string{"CLAUDE_CODE_SESSION_ID": "32042088-3d55", "T3CODE_THREAD_ID": "812926a6-94c3"}
	if got, want := session.Of(func(name string) string { return env[name] }), "t3code/812926a6-94c3"; got != want {
		t.Errorf("Of = %q, want %q", got, want)
	}
	delete(env, "T3CODE_THREAD_ID")
	if got, want := session.Of(func(name string) string { return env[name] }), "claude-code/32042088-3d55"; got != want {
		t.Errorf("Of = %q, want %q", got, want)
	}
	if got := session.Of(func(string) string { return "" }); got != "" {
		t.Errorf("Of = %q for a command no agent started, want none", got)
	}
}

func TestNameIsShortEnoughToRead(t *testing.T) {
	for id, want := range map[string]string{
		"t3code/812926a6-94c3-4dce-a031-c87b7a1b95e2":                       "T3 Code thread 812926a6",
		"t3code/thread:subagent:4519a696d3d92a42":                           "T3 Code thread 4519a696",
		"t3code/thread:delegated-task:command%3Amcp%3Ac93a%3Acdebb514-3c9b": "T3 Code thread cdebb514",
		"claude-code/32042088-3d55-479a":                                    "Claude Code session 32042088",
		"codex/019b":                                                        "Codex session 019b",
		"":                                                                  "",
	} {
		if got := session.Name(id); got != want {
			t.Errorf("Name(%q) = %q, want %q", id, got, want)
		}
	}
}
