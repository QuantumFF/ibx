package harness

import (
	"syscall"
	"testing"
)

func TestADetachedProcessOfASenderIsStoppedOnceItsTestIsCleanedUp(t *testing.T) {
	t.Parallel()
	var home string
	t.Run("start", func(t *testing.T) {
		s := NewSender(t)
		home = s.Home
		cmd := s.Command("sleep", "60")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Release() })
		if len(processesWithHome(home)) == 0 {
			t.Fatal("the process doesn't use the Sender's home folder")
		}
	})
	if left := processesWithHome(home); len(left) > 0 {
		t.Fatalf("processes %v still run, so they could write files while the Sender's home folder is deleted", left)
	}
}
