package remote

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

var sshOptions = []string{
	"-o", "BatchMode=yes",
	"-o", "ConnectTimeout=10",
	"-o", "ServerAliveInterval=15",
	"-o", "ServerAliveCountMax=8",
	"-o", "LogLevel=ERROR",
}

const sshUnreachable = 255

type Machine struct {
	Name string
}

type UnreachableError struct {
	Machine string
	Detail  string
}

func (e *UnreachableError) Error() string {
	detail := strings.TrimSpace(e.Detail)
	if detail == "" {
		detail = "ssh gave no reason"
	}
	return fmt.Sprintf("can't reach the Machine %s over SSH: %s", e.Machine, detail)
}

func (m Machine) Command(script string) *exec.Cmd {
	args := append(append([]string{}, sshOptions...), "--", m.Name, portable(script))
	return exec.Command("ssh", args...)
}

func (m Machine) Run(script string, stdin io.Reader) (string, error) {
	cmd := m.Command(script)
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", m.Failure(err, stderr.String())
	}
	return stdout.String(), nil
}

func (m Machine) Failure(err error, stderr string) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == sshUnreachable {
		return &UnreachableError{Machine: m.Name, Detail: stderr}
	}
	if errors.As(err, &exit) {
		return fmt.Errorf("the Machine %s: %w: %s", m.Name, err, strings.TrimSpace(stderr))
	}
	return fmt.Errorf("ssh to the Machine %s: %w", m.Name, err)
}

func (m Machine) RsyncShell() string {
	return "ssh " + strings.Join(sshOptions, " ")
}

func (m Machine) RsyncPath(path string) string {
	return m.Name + ":" + path
}

func portable(script string) string {
	encoded := base64.StdEncoding.EncodeToString([]byte(script))
	return `sh -c 'eval "$(echo ` + encoded + ` | base64 -d)"'`
}

func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
