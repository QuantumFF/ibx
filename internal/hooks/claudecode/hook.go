package claudecode

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/QuantumFF/ibx/internal/routing"
	"github.com/QuantumFF/ibx/internal/session"
)

const Agent = "claude-code"

type message struct {
	SessionID string                     `json:"session_id"`
	Cwd       string                     `json:"cwd"`
	ToolName  string                     `json:"tool_name"`
	ToolInput map[string]json.RawMessage `json:"tool_input"`
}

type output struct {
	HookEventName            string                     `json:"hookEventName"`
	PermissionDecision       string                     `json:"permissionDecision,omitempty"`
	PermissionDecisionReason string                     `json:"permissionDecisionReason,omitempty"`
	UpdatedInput             map[string]json.RawMessage `json:"updatedInput,omitempty"`
	AdditionalContext        string                     `json:"additionalContext,omitempty"`
}

type reply struct {
	HookSpecificOutput output `json:"hookSpecificOutput"`
}

func Reply(raw []byte, route func(routing.Request) (routing.Decision, error)) ([]byte, error) {
	var m message
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("the Claude Code hook reads one PreToolUse message as JSON: %w", err)
	}
	var command string
	if m.ToolName != "Bash" || json.Unmarshal(m.ToolInput["command"], &command) != nil || command == "" {
		return nil, nil
	}
	decision, err := route(routing.Request{Command: command, Dir: m.Cwd, Agent: Agent, Session: session.ID(session.ClaudeCode, m.SessionID), OnlyWholeCalls: sandboxIsOn(m.Cwd, os.Getenv)})
	if err != nil {
		return nil, err
	}
	out := output{HookEventName: "PreToolUse"}
	switch decision.Action {
	case routing.Send:
		call, err := json.Marshal(decision.Call)
		if err != nil {
			return nil, err
		}
		out.UpdatedInput = make(map[string]json.RawMessage, len(m.ToolInput))
		for k, v := range m.ToolInput {
			out.UpdatedInput[k] = v
		}
		out.UpdatedInput["command"] = call
		out.AdditionalContext = decision.Message
	case routing.KeepLocal, routing.KeepLocalWithAdvice:
		if decision.Message == "" {
			return nil, nil
		}
		out.AdditionalContext = decision.Message
	case routing.Refuse:
		out.PermissionDecision = "deny"
		out.PermissionDecisionReason = decision.Message
	default:
		return nil, nil
	}
	return json.Marshal(reply{HookSpecificOutput: out})
}
