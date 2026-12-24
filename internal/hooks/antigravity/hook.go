package antigravity

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/routing"
)

const (
	Agent       = "antigravity"
	shellTool   = "run_command"
	commandLine = "CommandLine"
)

type message struct {
	HookEventName string `json:"hookEventName"`
	Cwd           string `json:"cwd"`
	ToolCall      struct {
		Name string `json:"name"`
		Args struct {
			CommandLine string `json:"CommandLine"`
		} `json:"args"`
	} `json:"toolCall"`
}

type Reply struct {
	Decision  string            `json:"decision,omitempty"`
	Reason    string            `json:"reason,omitempty"`
	Overwrite map[string]string `json:"overwrite,omitempty"`
}

func Hook(in io.Reader, out io.Writer, workingDir string, d dirs.Dirs) error {
	var m message
	if err := json.NewDecoder(in).Decode(&m); err != nil {
		return fmt.Errorf("ibx hook antigravity reads one PreToolUse message from Antigravity CLI: %w", err)
	}
	reply, err := answer(m, workingDir, d)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(reply)
}

func answer(m message, workingDir string, d dirs.Dirs) (Reply, error) {
	if m.HookEventName != "PreToolUse" || m.ToolCall.Name != shellTool || m.ToolCall.Args.CommandLine == "" {
		return Reply{}, nil
	}
	dir := m.Cwd
	if dir == "" {
		dir = workingDir
	}
	decision, err := routing.Route(routing.Request{Command: m.ToolCall.Args.CommandLine, Dir: dir, Agent: Agent, Sandboxed: true}, d)
	if err != nil {
		return Reply{}, err
	}
	switch decision.Action {
	case routing.Send:
		return Reply{Decision: "allow", Overwrite: map[string]string{commandLine: decision.Call}}, nil
	case routing.KeepLocal, routing.KeepLocalWithAdvice:
		if decision.Message == "" {
			return Reply{}, nil
		}
		return Reply{Decision: "allow", Reason: decision.Message}, nil
	case routing.Refuse:
		return Reply{Decision: "deny", Reason: decision.Message}, nil
	}
	return Reply{}, nil
}
