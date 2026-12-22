package codex

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/QuantumFF/ibx/internal/report"
	"github.com/QuantumFF/ibx/internal/routing"
	"github.com/QuantumFF/ibx/internal/session"
)

const Agent = "codex"

type message struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	ToolName  string `json:"tool_name"`
	ToolInput struct {
		Command string `json:"command"`
	} `json:"tool_input"`
}

type reply struct {
	SystemMessage      string         `json:"systemMessage,omitempty"`
	HookSpecificOutput *specificReply `json:"hookSpecificOutput,omitempty"`
}

type specificReply struct {
	HookEventName            string        `json:"hookEventName"`
	PermissionDecision       string        `json:"permissionDecision,omitempty"`
	PermissionDecisionReason string        `json:"permissionDecisionReason,omitempty"`
	UpdatedInput             *updatedInput `json:"updatedInput,omitempty"`
	AdditionalContext        string        `json:"additionalContext,omitempty"`
}

type updatedInput struct {
	Command string `json:"command"`
}

type Router func(routing.Request) (routing.Decision, error)

func Hook(in io.Reader, out io.Writer, route Router) error {
	var m message
	if err := json.NewDecoder(in).Decode(&m); err != nil {
		return answer(out, reply{SystemMessage: report.Prefix + "the Codex hook couldn't read its message, so the command stays in Codex's sandbox: " + err.Error()})
	}
	if m.ToolName != "Bash" || m.ToolInput.Command == "" {
		return nil
	}
	decision, err := route(routing.Request{Command: m.ToolInput.Command, Dir: m.Cwd, Agent: Agent, Session: session.ID(session.Codex, m.SessionID), Sandboxed: true})
	if err != nil {
		return answer(out, reply{SystemMessage: report.Prefix + "Routing failed, so the command stays in Codex's sandbox: " + err.Error()})
	}
	switch decision.Action {
	case routing.Send:
		return answer(out, reply{HookSpecificOutput: &specificReply{
			HookEventName:      "PreToolUse",
			PermissionDecision: "allow",
			UpdatedInput:       &updatedInput{Command: decision.Call},
			AdditionalContext:  decision.Message,
		}})
	case routing.KeepLocal, routing.KeepLocalWithAdvice:
		if decision.Message == "" {
			return nil
		}
		return answer(out, reply{HookSpecificOutput: &specificReply{HookEventName: "PreToolUse", AdditionalContext: decision.Message}})
	case routing.Refuse:
		return answer(out, reply{HookSpecificOutput: &specificReply{
			HookEventName:            "PreToolUse",
			PermissionDecision:       "deny",
			PermissionDecisionReason: decision.Message,
		}})
	}
	return nil
}

func answer(out io.Writer, r reply) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, string(data))
	return err
}
