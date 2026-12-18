package main_test

import (
	"os"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

func TestInsideWSLIbxSaysOnceThatWSLIsExperimental(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)

	var notices []string
	for range 3 {
		cmd := sender.Command(ibx, "machine", "list")
		cmd.Env = append(cmd.Env, "WSL_DISTRO_NAME=Ubuntu")
		exit, _, stderr := run(t, cmd)
		if exit != 0 {
			t.Fatalf("ibx machine list exited %d: %s", exit, stderr)
		}
		notices = append(notices, stderr)
	}
	if !hasIBXPrefix(notices[0]) || !strings.Contains(notices[0], "WSL") || !strings.Contains(notices[0], "experimental") {
		t.Errorf("first run printed %q, want an ibx notice that WSL is experimental", notices[0])
	}
	if notices[1] != "" || notices[2] != "" {
		t.Errorf("later runs printed %q and %q, want nothing", notices[1], notices[2])
	}
}

func TestOutsideWSLIbxPrintsNoNotice(t *testing.T) {
	t.Parallel()

	if os.Getenv("WSL_DISTRO_NAME") != "" {
		t.Skip("this Sender is inside WSL")
	}
	if release, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil && strings.Contains(strings.ToLower(string(release)), "microsoft") {
		t.Skip("this Sender is inside WSL")
	}
	exit, _, stderr := run(t, harness.NewSender(t).Command(harness.BuildIBX(t, ""), "machine", "list"))
	if exit != 0 || stderr != "" {
		t.Errorf("exited %d with stderr %q, want 0 and nothing", exit, stderr)
	}
}
