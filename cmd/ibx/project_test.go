package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (p *project) ibxIn(dir string, args ...string) (exit int, stdout, stderr string) {
	p.t.Helper()
	cmd := p.sender.Command(p.ibx, args...)
	cmd.Dir = dir
	exit, stdout, stderr = run(p.t, cmd)
	return exit, strings.ReplaceAll(stdout, p.sender.Home, "~"), strings.ReplaceAll(stderr, p.sender.Home, "~")
}

func (p *project) mustIBX(dir string, args ...string) string {
	p.t.Helper()
	exit, stdout, stderr := p.ibxIn(dir, args...)
	if exit != 0 {
		p.t.Fatalf("ibx %v exited %d\n%s", args, exit, stderr)
	}
	return stdout
}

func TestTurningOnSavesSettingsSuggestedByLockfiles(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.write(filepath.Join(p.checkout, "pnpm-lock.yaml"), "lockfileVersion: '9.0'\n")
	p.write(filepath.Join(p.checkout, "playwright.config.ts"), "export default {}\n")

	p.mustIBX(p.checkout, "project", "on")

	want := `commands."pnpm build".heavy = true  project
commands."pnpm build".repeatable = true  project
commands."pnpm lint".heavy = true  project
commands."pnpm lint".repeatable = true  project
commands."pnpm test".heavy = true  project
commands."pnpm test".repeatable = true  project
returned = ["playwright-report", "test-results"]  project
`
	if got := valueLines(p.mustSettings(p.checkout)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestTurningOnPrintsInstructionsForTheAgent(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	out := p.mustIBX(p.checkout, "project", "on")
	for _, want := range []string{"Saved ~/src/shop/ibx.toml", "ibx project save", "ibx run '<command>'", "125", "[setup]", "ibx setup share", "sudo"} {
		if !strings.Contains(out, want) {
			t.Errorf("instructions lack %q:\n%s", want, out)
		}
	}
}

func TestEveryCheckoutOfAProjectSeesThatItIsTurnedOn(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.git(p.checkout, "commit", "-q", "--allow-empty", "-m", "start")
	worktree := filepath.Join(p.sender.Home, "src", "shop-feature")
	p.git(p.checkout, "worktree", "add", "-q", "-b", "feature", worktree)
	status := func() string { return strings.SplitN(p.mustIBX(worktree, "project", "status"), "\n", 2)[0] }

	if got := status(); !strings.HasSuffix(got, " is off") {
		t.Errorf("before turning on: %q", got)
	}
	p.mustIBX(p.checkout, "project", "on")
	if got := status(); !strings.HasSuffix(got, " is on") {
		t.Errorf("after turning on: %q", got)
	}
	p.mustIBX(p.checkout, "project", "off")
	if got := status(); !strings.HasSuffix(got, " is off") {
		t.Errorf("after turning off: %q", got)
	}
}

func TestTurningOnKeepsAnExistingSettingsFile(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.write(filepath.Join(p.checkout, "pnpm-lock.yaml"), "")
	committed := "os = \"linux\"\n"
	p.write(filepath.Join(p.checkout, "ibx.toml"), committed)

	out := p.mustIBX(p.checkout, "project", "on")

	if !strings.Contains(out, "Kept ~/src/shop/ibx.toml") {
		t.Errorf("got\n%s", out)
	}
	if got, _ := os.ReadFile(filepath.Join(p.checkout, "ibx.toml")); string(got) != committed {
		t.Errorf("ibx.toml became %q", got)
	}
	if got := p.mustIBX(p.checkout, "project", "status"); !strings.Contains(got, "not saved by ibx") {
		t.Errorf("settings ibx didn't save count as saved:\n%s", got)
	}
}

func TestStatusTellsWhetherIbxSavedTheSettings(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	file := filepath.Join(p.checkout, "ibx.toml")
	saved := func() string { return strings.SplitN(p.mustIBX(p.checkout, "project", "status"), "\n", 2)[1] }

	if got := saved(); got != "~/src/shop/ibx.toml does not exist\n" {
		t.Errorf("before turning on: %q", got)
	}
	p.mustIBX(p.checkout, "project", "on")
	if got := saved(); got != "~/src/shop/ibx.toml was saved by ibx on this Sender\n" {
		t.Errorf("after turning on: %q", got)
	}
	p.write(file, "os = \"linux\"\n")
	if got := saved(); got != "~/src/shop/ibx.toml was not saved by ibx on this Sender and waits for approval; list what waits with: ibx approvals\n" {
		t.Errorf("after a hand edit: %q", got)
	}
	cmd := p.sender.Command(p.ibx, "project", "save")
	cmd.Dir = p.checkout
	cmd.Stdin = strings.NewReader("arch = \"arm64\"\n")
	if exit, _, stderr := run(t, cmd); exit != 0 {
		t.Fatalf("ibx project save exited %d\n%s", exit, stderr)
	}
	if got, _ := os.ReadFile(file); string(got) != "arch = \"arm64\"\n" {
		t.Errorf("ibx.toml is %q", got)
	}
	if got := saved(); got != "~/src/shop/ibx.toml was saved by ibx on this Sender\n" {
		t.Errorf("after ibx project save: %q", got)
	}
}

func TestSavingInvalidSettingsChangesNothing(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.mustIBX(p.checkout, "project", "on")
	file := filepath.Join(p.checkout, "ibx.toml")
	before, _ := os.ReadFile(file)

	cmd := p.sender.Command(p.ibx, "project", "save")
	cmd.Dir = p.checkout
	cmd.Stdin = strings.NewReader("os = \"windows\"\n")
	exit, _, stderr := run(t, cmd)

	if exit != ibxFailure || !strings.Contains(stderr, "ibx.toml: os \"windows\"") {
		t.Errorf("exit %d, stderr %q", exit, stderr)
	}
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Errorf("ibx.toml changed from %q to %q", before, after)
	}
}

func TestTurningOnWithNothingToSuggestSavesAnEmptySettingsFile(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.mustIBX(p.checkout, "project", "on")
	if got := valueLines(p.mustSettings(p.checkout)); got != "" {
		t.Errorf("got\n%s", got)
	}
	if !strings.Contains(p.mustSettings(p.checkout), "project file ~/src/shop/ibx.toml\n") {
		t.Errorf("ibx.toml was not written")
	}
}

func TestTurningOnOutsideAGitRepositoryFails(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	exit, _, stderr := p.ibxIn(t.TempDir(), "project", "on")
	if exit != ibxFailure || !strings.Contains(stderr, "not inside a git repository") {
		t.Errorf("exit %d, stderr %q", exit, stderr)
	}
}
