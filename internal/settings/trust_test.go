package settings_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/settings"
)

func newCheckout(t *testing.T) project.Checkout {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	c, err := project.Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func editByHand(t *testing.T, c project.Checkout, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(c.Root, "ibx.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOnlySettingsIbxSavedOrAPersonApprovedAreTrusted(t *testing.T) {
	c, state := newCheckout(t), t.TempDir()
	trusted := func() error { return settings.RequireTrusted(c, state) }

	if err := trusted(); err != nil {
		t.Errorf("without ibx.toml: %v", err)
	}
	if err := settings.SaveProjectFile(c, state, []byte("os = \"linux\"\n")); err != nil {
		t.Fatal(err)
	}
	if err := trusted(); err != nil {
		t.Errorf("after saving through ibx: %v", err)
	}
	editByHand(t, c, "arch = \"arm64\"\n")
	if err := trusted(); !errors.Is(err, settings.ErrWaitingForApproval) {
		t.Errorf("after a hand edit: %v", err)
	}
	waiting, err := settings.WaitingApprovals(c, state)()
	if err != nil || len(waiting) != 1 {
		t.Fatalf("waiting %v, %v", waiting, err)
	}
	if err := waiting[0].Grant(); err != nil {
		t.Fatal(err)
	}
	if err := trusted(); err != nil {
		t.Errorf("after approval: %v", err)
	}
	editByHand(t, c, "arch = \"amd64\"\n")
	if err := trusted(); !errors.Is(err, settings.ErrWaitingForApproval) {
		t.Errorf("after another hand edit: %v", err)
	}
}

func TestApprovingGrantsTheSettingsThePersonSaw(t *testing.T) {
	c, state := newCheckout(t), t.TempDir()
	editByHand(t, c, "os = \"linux\"\n")
	waiting, err := settings.WaitingApprovals(c, state)()
	if err != nil || len(waiting) != 1 {
		t.Fatalf("waiting %v, %v", waiting, err)
	}
	editByHand(t, c, "os = \"darwin\"\n")

	if err := waiting[0].Grant(); err != nil {
		t.Fatal(err)
	}
	if err := settings.RequireTrusted(c, state); !errors.Is(err, settings.ErrWaitingForApproval) {
		t.Errorf("settings changed after they were shown count as approved: %v", err)
	}
}
