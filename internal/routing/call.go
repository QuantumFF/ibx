package routing

import (
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
)

var agentName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

const sandboxedOption = "--sandboxed"

type Invocation struct {
	Command   string
	Agent     string
	Sandboxed bool
}

func Call(command, agent string) string {
	return Invocation{Command: command, Agent: agent}.Line()
}

func SandboxedCall(command, agent string) string {
	return Invocation{Command: command, Agent: agent, Sandboxed: true}.Line()
}

func (inv Invocation) Line() string {
	var b strings.Builder
	b.WriteString("ibx run")
	if agentName.MatchString(inv.Agent) {
		b.WriteString(" --agent " + inv.Agent)
	}
	if inv.Sandboxed {
		b.WriteString(" " + sandboxedOption)
	}
	if strings.Contains(inv.Command, "'") {
		b.WriteString(" --b64 " + base64.StdEncoding.EncodeToString([]byte(inv.Command)))
	} else {
		b.WriteString(" '" + inv.Command + "'")
	}
	return b.String()
}

func ParseCall(args []string) (Invocation, error) {
	var inv Invocation
options:
	for len(args) > 0 {
		switch {
		case len(args) >= 2 && args[0] == "--agent":
			inv.Agent, args = args[1], args[2:]
		case args[0] == sandboxedOption:
			inv.Sandboxed, args = true, args[1:]
		default:
			break options
		}
	}
	if len(args) == 2 && args[0] == "--b64" {
		decoded, err := base64.StdEncoding.DecodeString(args[1])
		if err != nil {
			return Invocation{}, errors.New("--b64 needs base64 text: " + err.Error())
		}
		inv.Command = string(decoded)
		return inv, nil
	}
	if len(args) == 0 {
		return Invocation{}, errors.New("ibx run needs a command")
	}
	inv.Command = strings.Join(args, " ")
	return inv, nil
}
