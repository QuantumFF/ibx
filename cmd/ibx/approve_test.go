package main_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

func (p *project) waitingSettings() string {
	p.t.Helper()
	for _, line := range strings.Split(p.mustIBX(p.checkout, "approvals"), "\n") {
		id, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		if strings.HasPrefix(id, "settings-") && strings.Contains(rest, "~/src/shop/ibx.toml") {
			return id
		}
	}
	return ""
}

func (p *project) approveInTerminal(id, answer string) (exit int, output string) {
	p.t.Helper()
	cmd := p.sender.Command(p.ibx, "approve", id)
	cmd.Dir = p.checkout
	term := harness.StartInTerminal(p.t, cmd)
	term.WaitFor(p.t, "[y/N]")
	term.Type(p.t, answer+"\n")
	exit, output, err := term.Wait()
	if err != nil {
		p.t.Fatal(err)
	}
	return exit, output
}

func TestSettingsSavedThroughIbxNeedNoApproval(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.mustIBX(p.checkout, "project", "on")

	if got := p.mustIBX(p.checkout, "approvals"); got != "Nothing waits for approval.\n" {
		t.Errorf("got %q", got)
	}
}

func TestSettingsIbxDidNotSaveWaitForApproval(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.write(filepath.Join(p.checkout, "ibx.toml"), "os = \"linux\"\n")

	out := p.mustIBX(p.checkout, "approvals")
	if p.waitingSettings() == "" || !strings.Contains(out, "ibx approve") {
		t.Errorf("no waiting approval for the settings:\n%s", out)
	}
	if got := p.mustSettings(p.checkout); !strings.Contains(got, "waits for approval") {
		t.Errorf("ibx settings doesn't say the settings wait for approval:\n%s", got)
	}
	if got := p.mustIBX(p.checkout, "project", "status"); !strings.Contains(got, "waits for approval") {
		t.Errorf("ibx project status doesn't say the settings wait for approval:\n%s", got)
	}
}

func TestAnApprovalHoldsUntilTheSettingsChange(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	file := filepath.Join(p.checkout, "ibx.toml")
	p.write(file, "os = \"linux\"\n")
	id := p.waitingSettings()

	exit, output := p.approveInTerminal(id, "y")
	if exit != 0 || !strings.Contains(output, "os = \"linux\"") {
		t.Fatalf("exit %d, the person didn't see the settings:\n%s", exit, output)
	}
	if got := p.mustIBX(p.checkout, "approvals"); got != "Nothing waits for approval.\n" {
		t.Errorf("after approving: %q", got)
	}
	if got := p.mustIBX(p.checkout, "project", "status"); !strings.Contains(got, "was approved on this Sender") {
		t.Errorf("after approving:\n%s", got)
	}

	p.write(file, "os = \"linux\"\narch = \"arm64\"\n")
	if changed := p.waitingSettings(); changed == "" || changed == id {
		t.Errorf("changed settings wait under %q, approved ones were %q", changed, id)
	}
}

func TestRefusingLeavesTheSettingsWaiting(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.write(filepath.Join(p.checkout, "ibx.toml"), "os = \"linux\"\n")
	id := p.waitingSettings()

	if exit, output := p.approveInTerminal(id, "n"); exit != 0 {
		t.Fatalf("exit %d\n%s", exit, output)
	}
	if p.waitingSettings() != id {
		t.Error("the settings no longer wait after a refusal")
	}
}

func TestApprovingNeedsAnInteractiveTerminal(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.write(filepath.Join(p.checkout, "ibx.toml"), "os = \"linux\"\n")
	id := p.waitingSettings()

	cmd := p.sender.Command(p.ibx, "approve", id)
	cmd.Dir = p.checkout
	cmd.Stdin = strings.NewReader("y\n")
	exit, _, stderr := run(t, cmd)

	if exit != ibxFailure || !strings.Contains(stderr, "terminal") {
		t.Errorf("exit %d, stderr %q", exit, stderr)
	}
	if p.waitingSettings() != id {
		t.Error("the settings were approved without a terminal")
	}
}

func TestApprovingSettingsThatChangedMeanwhileFails(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	file := filepath.Join(p.checkout, "ibx.toml")
	p.write(file, "os = \"linux\"\n")
	id := p.waitingSettings()
	p.write(file, "os = \"darwin\"\n")

	cmd := p.sender.Command(p.ibx, "approve", id)
	cmd.Dir = p.checkout
	term := harness.StartInTerminal(t, cmd)
	exit, output, err := term.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if exit != ibxFailure || !strings.Contains(output, "ibx approvals") {
		t.Errorf("exit %d\n%s", exit, output)
	}
}
