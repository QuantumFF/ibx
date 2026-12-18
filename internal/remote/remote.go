package remote

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

var sshOptions = []string{
	"-o", "BatchMode=yes",
	"-o", "ConnectTimeout=10",
	"-o", "ServerAliveInterval=15",
	"-o", "ServerAliveCountMax=8",
	"-o", "LogLevel=ERROR",
}

const (
	sshUnreachable = 255
	socketPathMax  = 104
	controlHashLen = 40
	sharedFor      = "10m"
)

type Machine struct {
	Name    string
	Sockets string
	Here    bool
}

func Sender() Machine {
	name, err := os.Hostname()
	if err != nil {
		name = "localhost"
	}
	return Machine{Name: name, Here: true}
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
	if m.Here {
		cmd := exec.Command("sh", "-c", script)
		if home, err := os.UserHomeDir(); err == nil {
			cmd.Dir = home
		}
		return cmd
	}
	args := append(m.options(), "--", m.Name, portable(script))
	return exec.Command("ssh", args...)
}

func (m Machine) Disconnect() {
	if m.Here || !m.shared() {
		return
	}
	_ = exec.Command("ssh", append(m.options(), "-O", "exit", "--", m.Name)...).Run()
}

func (m Machine) options() []string {
	options := append([]string{}, sshOptions...)
	if m.shared() {
		options = append(options,
			"-o", "ControlMaster=auto",
			"-o", "ControlPath="+m.Sockets+"/%C",
			"-o", "ControlPersist="+sharedFor)
	}
	return options
}

func (m Machine) shared() bool {
	if m.Sockets == "" || len(m.Sockets)+1+controlHashLen > socketPathMax || strings.ContainsAny(m.Sockets, "%'\" \t\n") {
		return false
	}
	if err := os.Mkdir(m.Sockets, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return false
	}
	info, err := os.Lstat(m.Sockets)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return false
	}
	sys, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(sys.Uid) == os.Getuid()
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
	if !m.Here && errors.As(err, &exit) && exit.ExitCode() == sshUnreachable {
		return &UnreachableError{Machine: m.Name, Detail: stderr}
	}
	if errors.As(err, &exit) {
		return fmt.Errorf("the Machine %s: %w: %s", m.Name, err, strings.TrimSpace(stderr))
	}
	if m.Here {
		return fmt.Errorf("the Sender %s: %w", m.Name, err)
	}
	return fmt.Errorf("ssh to the Machine %s: %w", m.Name, err)
}

func (m Machine) RsyncShell() string {
	return "ssh " + strings.Join(m.options(), " ")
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
