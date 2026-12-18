package sudo_test

import (
	"reflect"
	"testing"

	"github.com/QuantumFF/ibx/internal/sudo"
)

func commands(t *testing.T, script string) []string {
	t.Helper()
	got, err := sudo.Commands(script)
	if err != nil {
		t.Fatalf("Commands(%q) failed: %v", script, err)
	}
	return got
}

func TestCommandsAreTheExactTextOfEachSudoCall(t *testing.T) {
	t.Parallel()
	script := "echo start\nsudo apk add  nodejs # the runtime\nif true; then sudo tee /etc/x <<< \"$value\"; fi\necho done | sudo tee -a /etc/y\nsudo apk add  nodejs\nsudo tee /etc/z <<EOF\nline\nEOF\n"
	want := []string{"sudo apk add  nodejs", `sudo tee /etc/x <<< "$value"`, "sudo tee -a /etc/y", "sudo tee /etc/z <<EOF\nline\nEOF"}
	if got := commands(t, script); !reflect.DeepEqual(got, want) {
		t.Errorf("Commands gave %q, want %q", got, want)
	}
}

func TestAScriptWithoutSudoHasNoCommands(t *testing.T) {
	t.Parallel()
	for _, script := range []string{
		"echo before sudo\nsudoku solve\n",
		"printf '%s\\n' sudo\n",
		"command -v sudo\n",
		"command -V sudo >/dev/null\n",
		"env SUDO=1 make\n",
		"cat /etc/sudoers.d/ibx\n",
	} {
		if got := commands(t, script); len(got) != 0 {
			t.Errorf("Commands(%q) gave %q, want none", script, got)
		}
	}
}

func TestEveryFormThatRunsSudoNeedsApproval(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		"/usr/bin/sudo apk add nodejs",
		"./sudo apk add nodejs",
		`"sudo" apk add nodejs`,
		"'/usr/bin/sudo' apk add nodejs",
		"command sudo apk add nodejs",
		"command -p sudo apk add nodejs",
		"exec sudo apk add nodejs",
		"exec -a name sudo apk add nodejs",
		"exec -c /usr/bin/sudo apk add nodejs",
		"env sudo apk add nodejs",
		"/usr/bin/env PATH=/usr/bin sudo apk add nodejs",
		"env -i -u HOME A=1 sudo apk add nodejs",
		"env -C /tmp sudo apk add nodejs",
		"env --unset HOME sudo apk add nodejs",
		"env -S 'sudo apk add' nodejs",
		"env -- sudo apk add nodejs",
		"command env exec sudo apk add nodejs",
		"A=1 sudo apk add nodejs",
		`\sudo apk add nodejs`,
		`su\do apk add nodejs`,
		"nice sudo apk add nodejs",
		"nice -n 5 /usr/bin/sudo apk add nodejs",
		"nohup sudo apk add nodejs",
		"timeout 60 sudo apk add nodejs",
		"xargs -a packages sudo apk add",
		"doas apk add nodejs",
		"command doas apk add nodejs",
		"stdbuf -oL sudo apk add nodejs",
	} {
		if got := commands(t, "echo start\n"+command+"\n"); !reflect.DeepEqual(got, []string{command}) {
			t.Errorf("Commands gave %q for %q, want it", got, command)
		}
	}
}

func TestAScriptThatDoesntParseIsRefused(t *testing.T) {
	t.Parallel()
	got, err := sudo.Commands("if true; then\n/usr/bin/sudo apk add nodejs\n")
	if err == nil {
		t.Errorf("Commands gave %q and no error for a script that doesn't parse", got)
	}
}

func TestTimeKeepsTheSudoCommandItTimes(t *testing.T) {
	t.Parallel()
	if got := commands(t, "time -p sudo apk add nodejs\n"); !reflect.DeepEqual(got, []string{"sudo apk add nodejs"}) {
		t.Errorf("Commands gave %q, want the timed sudo command", got)
	}
}

func TestRewriteReplacesTheWholeSudoWordAcrossALineContinuation(t *testing.T) {
	t.Parallel()
	got, err := sudo.Rewrite("su\\\ndo -n continued\nsudo -n plain\n", "ibx_sudo_f", "ibx_sudo_last", "ibx_sudo_password")
	if err != nil {
		t.Fatal(err)
	}
	if want := "ibx_sudo_f -n continued\nibx_sudo_last -n plain\n"; got != want {
		t.Errorf("Rewrite gave %q, want %q", got, want)
	}
}

func TestRewriteReplacesASudoInsideTheAssignmentOfAnotherSudo(t *testing.T) {
	t.Parallel()
	got, err := sudo.Rewrite("X=$(sudo cat /etc/a) sudo tee /etc/b\n", "ibx_sudo_f", "ibx_sudo_last", "ibx_sudo_password")
	if err != nil {
		t.Fatal(err)
	}
	if want := "X=$(ibx_sudo_f cat /etc/a) ibx_sudo_f tee /etc/b\n"; got != want {
		t.Errorf("Rewrite gave %q, want %q", got, want)
	}
}

func TestRewriteForgetsThePasswordInTheMainShellAfterABackgroundLastSudo(t *testing.T) {
	t.Parallel()
	got, err := sudo.Rewrite("sudo apk add nodejs\nsudo tee /etc/b <<EOF &#started\nline\nEOF\nwait\n", "ibx_sudo_f", "ibx_sudo_last", "ibx_sudo_password")
	if err != nil {
		t.Fatal(err)
	}
	if want := "ibx_sudo_f apk add nodejs\nibx_sudo_f tee /etc/b <<EOF & unset ibx_sudo_password;#started\nline\nEOF\nwait\n"; got != want {
		t.Errorf("Rewrite gave %q, want %q", got, want)
	}
}
