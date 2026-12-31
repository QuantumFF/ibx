package routing

import (
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
)

var agentName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

const (
	sandboxedOption = "--sandboxed"
	checkoutOption  = "--checkout"
	encodedOption   = "--b64"
)

type Invocation struct {
	Command   string
	Checkout  string
	Agent     string
	Sandboxed bool
}

func Call(command, agent string) string {
	return Invocation{Command: command, Agent: agent}.Line()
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
	if inv.Checkout != "" {
		b.WriteString(" " + checkoutOption + " " + quoted(inv.Checkout))
	}
	b.WriteString(" " + quoted(inv.Command))
	return b.String()
}

func quoted(s string) string {
	if strings.Contains(s, "'") {
		return encodedOption + " " + base64.StdEncoding.EncodeToString([]byte(s))
	}
	return "'" + s + "'"
}

func unquoted(args []string) (value string, rest []string, err error) {
	if len(args) < 2 || args[0] != encodedOption {
		return args[0], args[1:], nil
	}
	decoded, err := base64.StdEncoding.DecodeString(args[1])
	if err != nil {
		return "", nil, errors.New(encodedOption + " needs base64 text: " + err.Error())
	}
	return string(decoded), args[2:], nil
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
		case len(args) >= 2 && args[0] == checkoutOption:
			var err error
			if inv.Checkout, args, err = unquoted(args[1:]); err != nil {
				return Invocation{}, err
			}
		default:
			break options
		}
	}
	if len(args) == 2 && args[0] == encodedOption {
		var err error
		inv.Command, _, err = unquoted(args)
		if err != nil {
			return Invocation{}, err
		}
		return inv, nil
	}
	if len(args) == 0 {
		return Invocation{}, errors.New("ibx run needs a command")
	}
	inv.Command = strings.Join(args, " ")
	return inv, nil
}
