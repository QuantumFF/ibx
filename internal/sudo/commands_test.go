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
		"echo sudo\nsudoku solve\n",
		"command -v sudo\n",
		"command -V sudo >/dev/null\n",
		"env SUDO=1 make\n",
		"exec make sudo\n",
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
