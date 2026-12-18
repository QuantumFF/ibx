package main_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

type project struct {
	t        *testing.T
	sender   *harness.Sender
	ibx      string
	checkout string
}

func newProject(t *testing.T) *project {
	t.Helper()
	p := &project{t: t, sender: harness.NewSender(t), ibx: harness.BuildIBX(t, "")}
	p.checkout = filepath.Join(p.sender.Home, "src", "shop")
	if err := os.MkdirAll(p.checkout, 0o755); err != nil {
		t.Fatal(err)
	}
	p.git(p.checkout, "init", "-q", "-b", "main")
	return p
}

func (p *project) git(dir string, args ...string) {
	p.t.Helper()
	cmd := p.sender.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		p.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (p *project) write(path, content string) {
	p.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p *project) settings(dir string) (stdout, stderr string, exit int) {
	p.t.Helper()
	var out, errOut strings.Builder
	cmd := p.sender.Command(p.ibx, "settings")
	cmd.Dir = dir
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exitErr):
		exit = exitErr.ExitCode()
	default:
		p.t.Fatalf("%s: %v", cmd, err)
	}
	return strings.ReplaceAll(out.String(), p.sender.Home, "~"), strings.ReplaceAll(errOut.String(), p.sender.Home, "~"), exit
}

func (p *project) mustSettings(dir string) string {
	p.t.Helper()
	out, errOut, exit := p.settings(dir)
	if exit != 0 {
		p.t.Fatalf("ibx settings exited %d\n%s", exit, errOut)
	}
	return out
}

func (p *project) personalFile() string {
	p.t.Helper()
	for _, line := range strings.Split(p.mustSettings(p.checkout), "\n") {
		if path, ok := strings.CutPrefix(line, "personal file "); ok {
			path, _, _ = strings.Cut(path, " ")
			return strings.Replace(path, "~", p.sender.Home, 1)
		}
	}
	p.t.Fatal("ibx settings named no personal file")
	return ""
}

func valueLines(out string) string {
	_, values, _ := strings.Cut(out, "\n\n")
	return values
}

func TestSettingsComeFromTheCommittedFile(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.write(filepath.Join(p.checkout, "ibx.toml"), `returned = ["test-results", "playwright-report"]
os = "linux"

[commands."pnpm test"]
heavy = true
repeatable = true
`)

	want := `commands."pnpm test".heavy = true  project
commands."pnpm test".repeatable = true  project
os = "linux"  project
returned = ["test-results", "playwright-report"]  project
`
	if got := valueLines(p.mustSettings(p.checkout)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestPersonalSettingsOverrideTheProjectsValueForValue(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.write(filepath.Join(p.checkout, "ibx.toml"), `returned = ["test-results"]
memory = "4G"

[commands."pnpm test"]
heavy = true
repeatable = true
`)
	p.write(p.personalFile(), `memory = "8G"

[commands."pnpm test"]
repeatable = false

[commands."cargo build"]
heavy = true
`)

	want := `commands."cargo build".heavy = true  personal
commands."pnpm test".heavy = true  project
commands."pnpm test".repeatable = false  personal
memory = "8G"  personal
returned = ["test-results"]  project
`
	if got := valueLines(p.mustSettings(p.checkout)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestPersonalSettingsStayOutOfTheRepository(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	personal := p.personalFile()
	if strings.HasPrefix(personal, p.checkout) {
		t.Errorf("personal file %s is inside the Checkout %s", personal, p.checkout)
	}
	if !strings.HasPrefix(personal, filepath.Join(p.sender.Home, ".config", "ibx-dev")) {
		t.Errorf("personal file %s is outside the development build's settings folder", personal)
	}
}

func TestEveryCheckoutOfAProjectSeesTheSameSettings(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	p.write(filepath.Join(p.checkout, "ibx.toml"), "[commands.\"pnpm test\"]\nheavy = true\n")
	p.git(p.checkout, "add", "ibx.toml")
	p.git(p.checkout, "commit", "-q", "-m", "settings")
	p.write(p.personalFile(), "os = \"linux\"\n")
	worktree := filepath.Join(p.sender.Home, "src", "shop-feature")
	p.git(p.checkout, "worktree", "add", "-q", "-b", "feature", worktree)
	subfolder := filepath.Join(worktree, "packages", "web")
	if err := os.MkdirAll(subfolder, 0o755); err != nil {
		t.Fatal(err)
	}

	main := valueLines(p.mustSettings(p.checkout))
	if got := valueLines(p.mustSettings(subfolder)); got != main {
		t.Errorf("worktree sees\n%s\nmain Checkout sees\n%s", got, main)
	}
	if !strings.Contains(main, "os = \"linux\"  personal") {
		t.Errorf("personal settings missing from\n%s", main)
	}
}

func TestInvalidSettingsNameTheFileAndTheProblem(t *testing.T) {
	t.Parallel()

	cases := map[string]struct{ content, problem string }{
		"syntax":            {"returned = [\n", "line"},
		"unknown key":       {"retruned = [\"x\"]\n", "unknown setting retruned"},
		"wrong type":        {"[commands.\"pnpm test\"]\nheavy = \"yes\"\n", "heavy"},
		"bad os":            {"os = \"windows\"\n", "os \"windows\""},
		"bad memory":        {"memory = \"lots\"\n", "memory \"lots\""},
		"outside path":      {"returned = [\"../elsewhere\"]\n", "../elsewhere"},
		"replay_on outside": {"[setup]\nreplay_on = [\"/etc/passwd\"]\n", "/etc/passwd"},
		"shared name":       {"[setup]\nshared = [\"../node\"]\n", "../node"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p := newProject(t)
			file := filepath.Join(p.checkout, "ibx.toml")
			p.write(file, c.content)
			_, stderr, exit := p.settings(p.checkout)
			if exit != ibxFailure {
				t.Fatalf("ibx settings exited %d, want %d", exit, ibxFailure)
			}
			want := "ibx: ~/src/shop/ibx.toml: "
			if !strings.HasPrefix(stderr, want) || !strings.Contains(stderr, c.problem) {
				t.Errorf("got %q, want it to start with %q and mention %q", stderr, want, c.problem)
			}
		})
	}
}

func TestInvalidPersonalSettingsNameThePersonalFile(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	personal := p.personalFile()
	p.write(personal, "arch = \"sparc\"\n")
	_, stderr, exit := p.settings(p.checkout)
	if exit != ibxFailure {
		t.Fatalf("ibx settings exited %d, want %d", exit, ibxFailure)
	}
	want := "ibx: " + strings.Replace(personal, p.sender.Home, "~", 1) + ": arch \"sparc\""
	if !strings.HasPrefix(stderr, want) {
		t.Errorf("got %q, want it to start with %q", stderr, want)
	}
}

func TestSettingsOutsideAGitRepositoryFail(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	_, stderr, exit := p.settings(t.TempDir())
	if exit != ibxFailure {
		t.Fatalf("ibx settings exited %d, want %d", exit, ibxFailure)
	}
	if !strings.Contains(stderr, "not inside a git repository") {
		t.Errorf("got %q", stderr)
	}
}
