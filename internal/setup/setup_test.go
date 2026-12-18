package setup_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/setup"
)

const (
	password = "pw-5c1e"
	askpass  = "#!/bin/sh\nprintf '%s\\n' \"$IBX_SUDO_PASSWORD\"\n"
	fakeSudo = "#!/usr/bin/env bash\ngot=\nfor arg; do [ \"$arg\" = -A ] && got=$(\"$SUDO_ASKPASS\"); done\nprintf '%s:%s\\n' \"${!#}\" \"$got\" >> \"$SUDO_LOG\"\n[ \"${!#}\" != fail ] || exit 3\n"
)

func runWithPassword(t *testing.T, script string) (log, output string) {
	t.Helper()
	log, output, err := runScript(t, script)
	if err != nil {
		t.Fatalf("the script failed: %v\n%s", err, output)
	}
	return log, output
}

func runScript(t *testing.T, script string) (log, output string, err error) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"askpass": askpass, "bin/sudo": fakeSudo} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	command, err := setup.Script{Text: script}.Command(true)
	if err != nil {
		t.Fatal(err)
	}
	secret, secretW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := secretW.WriteString(password + "\n"); err != nil {
		t.Fatal(err)
	}
	_ = secretW.Close()
	defer func() { _ = secret.Close() }()
	cmd := exec.Command("bash", "-c", command)
	cmd.Env = append(os.Environ(), "PATH="+filepath.Join(dir, "bin")+":"+os.Getenv("PATH"), "SUDO_ASKPASS="+filepath.Join(dir, "askpass"), "SUDO_LOG="+filepath.Join(dir, "log"))
	cmd.ExtraFiles = []*os.File{secret}
	out, runErr := cmd.CombinedOutput()
	logged, err := os.ReadFile(filepath.Join(dir, "log"))
	if err != nil {
		t.Fatal(err)
	}
	return string(logged), string(out), runErr
}

func TestOnlyTheApprovedSudoStatementsGetThePassword(t *testing.T) {
	t.Parallel()
	script := `sudo -n approved
\sudo -A escaped
"sudo" -A quoted
eval "sudo -A evaluated"
run() { "$@"; }
run sudo -A wrapped
cmd=sudo
$cmd -A expanded
command sudo -A command
env sudo -A env
echo line | sudo tee piped
sudo() { command sudo -A "$@"; }
\sudo redefined
`
	want := "approved:" + password + "\nescaped:\nquoted:\nevaluated:\nwrapped:\nexpanded:\ncommand:\nenv:\npiped:" + password + "\nredefined:\n"
	if got, _ := runWithPassword(t, script); got != want {
		t.Errorf("sudo saw\n%s\nwant\n%s", got, want)
	}
}

func TestTracingTheScriptDoesntShowThePassword(t *testing.T) {
	t.Parallel()
	got, output := runWithPassword(t, "set -x\nsudo traced\n")
	if got != "traced:"+password+"\n" {
		t.Errorf("sudo saw %q, want the password", got)
	}
	if strings.Contains(output, password) {
		t.Errorf("the trace shows the password:\n%s", output)
	}
}

func TestTheScriptLosesThePasswordAfterItsLastSudoStatement(t *testing.T) {
	t.Parallel()
	got, output := runWithPassword(t, "sudo first\nsudo second <<EOF\nbody\nEOF\nset\n")
	if want := "first:" + password + "\nsecond:" + password + "\n"; got != want {
		t.Errorf("sudo saw\n%s\nwant\n%s", got, want)
	}
	if strings.Contains(output, password) {
		t.Errorf("set showed the password after the last sudo statement:\n%s", output)
	}
}

func TestASudoStatementInsideAFunctionOrLoopKeepsThePasswordToTheEnd(t *testing.T) {
	t.Parallel()
	script := "inner() { sudo inner; }\nsudo top\nfor i in 1; do sudo looped; done\ninner\n"
	want := "top:" + password + "\nlooped:" + password + "\ninner:" + password + "\n"
	if got, _ := runWithPassword(t, script); got != want {
		t.Errorf("sudo saw\n%s\nwant\n%s", got, want)
	}
}

func TestTheScriptKeepsTheStatusOfAFailingLastSudoStatement(t *testing.T) {
	t.Parallel()
	got, output, err := runScript(t, "set +e\nsudo fail\n")
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Errorf("the script ended with %v, want exit status 3 from its last sudo statement\n%s", err, output)
	}
	if want := "fail:" + password + "\n"; got != want {
		t.Errorf("sudo saw\n%s\nwant\n%s", got, want)
	}
}

func TestANegatedLastSudoStatementDoesntStopTheScript(t *testing.T) {
	t.Parallel()
	got, output := runWithPassword(t, "! sudo fail\nset\n")
	if want := "fail:" + password + "\n"; got != want {
		t.Errorf("sudo saw\n%s\nwant\n%s", got, want)
	}
	if strings.Contains(output, password) {
		t.Errorf("set showed the password after the last sudo statement:\n%s", output)
	}
}
