package harness

import (
	"os/exec"
	"testing"
)

func TestAProcessInATerminalHasExitedOnceItsTestIsCleanedUp(t *testing.T) {
	t.Parallel()
	cmd := exec.Command("sleep", "60")
	t.Run("start", func(t *testing.T) { StartInTerminal(t, cmd) })
	if cmd.ProcessState == nil {
		t.Fatal("the process wasn't waited for, so it could still write files while the test's folders are deleted")
	}
}
