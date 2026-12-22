package session

import "strings"

const (
	T3Code     = "t3code"
	Codex      = "codex"
	ClaudeCode = "claude-code"
)

const shortLength = 8

type source struct {
	variable string
	kind     string
	name     string
}

var sources = []source{
	{"T3CODE_THREAD_ID", T3Code, "T3 Code thread"},
	{"CODEX_THREAD_ID", Codex, "Codex session"},
	{"CLAUDE_CODE_SESSION_ID", ClaudeCode, "Claude Code session"},
}

func Variables() []string {
	names := make([]string, len(sources))
	for i, s := range sources {
		names[i] = s.variable
	}
	return names
}

func Of(lookup func(string) string) string {
	for _, s := range sources {
		if id := lookup(s.variable); id != "" {
			return ID(s.kind, id)
		}
	}
	return ""
}

func ID(kind, id string) string {
	if id == "" {
		return ""
	}
	return kind + "/" + id
}

func Name(session string) string {
	kind, id, _ := strings.Cut(session, "/")
	for _, s := range sources {
		if s.kind == kind {
			return s.name + " " + short(id)
		}
	}
	return session
}

func short(id string) string {
	id = strings.ReplaceAll(id, "%3A", ":")
	id = id[strings.LastIndexByte(id, ':')+1:]
	return id[:min(len(id), shortLength)]
}
