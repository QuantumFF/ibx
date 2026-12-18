package sudo_test

import (
	"reflect"
	"testing"

	"github.com/QuantumFF/ibx/internal/sudo"
)

func TestCommandsAreTheExactTextOfEachSudoCall(t *testing.T) {
	t.Parallel()
	script := "echo start\nsudo apk add  nodejs # the runtime\nif true; then sudo tee /etc/x <<< \"$value\"; fi\necho done | sudo tee -a /etc/y\nsudo apk add  nodejs\nsudo tee /etc/z <<EOF\nline\nEOF\n"
	want := []string{"sudo apk add  nodejs", `sudo tee /etc/x <<< "$value"`, "sudo tee -a /etc/y", "sudo tee /etc/z <<EOF\nline\nEOF"}
	if got := sudo.Commands(script); !reflect.DeepEqual(got, want) {
		t.Errorf("Commands gave %q, want %q", got, want)
	}
}

func TestAScriptWithoutSudoHasNoCommands(t *testing.T) {
	t.Parallel()
	if got := sudo.Commands("echo sudo\nsudoku solve\n"); len(got) != 0 {
		t.Errorf("Commands gave %q, want none", got)
	}
}
