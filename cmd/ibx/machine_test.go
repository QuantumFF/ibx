package main_test

import (
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

func TestAddedMachinesStayInThePool(t *testing.T) {
	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)

	for _, name := range []string{"alpha", "beta", "alpha"} {
		if out, err := sender.Command(ibx, "machine", "add", name).CombinedOutput(); err != nil {
			t.Fatalf("ibx machine add %s: %v\n%s", name, err, out)
		}
	}
	out, err := sender.Command(ibx, "machine", "list").Output()
	if err != nil {
		t.Fatalf("ibx machine list: %v", err)
	}
	if got, want := string(out), "alpha\nbeta\n"; got != want {
		t.Errorf("ibx machine list printed %q, want %q", got, want)
	}
}

func TestMachineNameMustBeAnSSHName(t *testing.T) {
	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)

	for _, name := range []string{"-oProxyCommand=true", "", "two words"} {
		exit, _, stderr := run(t, sender.Command(ibx, "machine", "add", name))
		if exit != ibxFailure || !hasIBXPrefix(stderr) {
			t.Errorf("ibx machine add %q exited %d with %q, want %d and an ibx message", name, exit, stderr, ibxFailure)
		}
	}
}
