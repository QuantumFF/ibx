package routing

import (
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
)

var agentName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func Call(command, agent string) string {
	var b strings.Builder
	b.WriteString("ibx run")
	if agentName.MatchString(agent) {
		b.WriteString(" --agent " + agent)
	}
	if strings.Contains(command, "'") {
		b.WriteString(" --b64 " + base64.StdEncoding.EncodeToString([]byte(command)))
	} else {
		b.WriteString(" '" + command + "'")
	}
	return b.String()
}

func ParseCall(args []string) (command, agent string, err error) {
	for len(args) >= 2 && args[0] == "--agent" {
		agent, args = args[1], args[2:]
	}
	if len(args) == 2 && args[0] == "--b64" {
		decoded, err := base64.StdEncoding.DecodeString(args[1])
		if err != nil {
			return "", "", errors.New("--b64 needs base64 text: " + err.Error())
		}
		return string(decoded), agent, nil
	}
	if len(args) == 0 {
		return "", "", errors.New("ibx run needs a command")
	}
	return strings.Join(args, " "), agent, nil
}
