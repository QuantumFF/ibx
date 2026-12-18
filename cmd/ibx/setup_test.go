package main_test

import (
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

type setupPool struct {
	ibx      string
	machines []*harness.Machine
	sender   *harness.Sender
	checkout string
}

func newSetupPool(t *testing.T, machines int, files map[string]string) *setupPool {
	t.Helper()
	ibx := harness.BuildTestIBX(t)
	ms := harness.StartMachines(t, machines)
	sender := harness.NewSender(t, ms...)
	for _, m := range ms {
		sender.AddMachine(t, ibx, m)
	}
	return &setupPool{ibx: ibx, machines: ms, sender: sender, checkout: sender.NewCheckout(t, files)}
}

func (p *setupPool) ibxIn(t *testing.T, dir, stdin string, args ...string) (exit int, stdout, stderr string) {
	t.Helper()
	cmd := p.sender.Command(p.ibx, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	return run(t, cmd)
}

func (p *setupPool) save(t *testing.T, dir, settings string) {
	t.Helper()
	if exit, _, stderr := p.ibxIn(t, dir, settings, "project", "save"); exit != 0 {
		t.Fatalf("ibx project save exited %d\n%s", exit, stderr)
	}
}

func (p *setupPool) mustRun(t *testing.T, dir, command string) string {
	t.Helper()
	exit, stdout, stderr := p.ibxIn(t, dir, "", "run", command)
	if exit != 0 {
		t.Fatalf("ibx run %q exited %d\nstdout %q\nstderr %q", command, exit, stdout, stderr)
	}
	return stdout
}

func countLines(t *testing.T, m *harness.Machine, file string) int {
	t.Helper()
	return strings.Count(m.Exec(t, "cat "+file+" 2>/dev/null || true"), "\n")
}

const countingScript = `[setup]
script = """
echo ran >> ~/project-setups
mkdir -p ~/tools && echo tool > ~/tools/made-by-setup
"""
`

func TestAProjectsSetupScriptRunsBeforeItsFirstRunOnAMachine(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"a.txt": "a\n"})
	m := p.machines[0]
	p.save(t, p.checkout, countingScript)

	if got := p.mustRun(t, p.checkout, "cat ~/tools/made-by-setup"); got != "tool\n" {
		t.Errorf("the first Run printed %q, want the file the Setup Script made", got)
	}
	p.mustRun(t, p.checkout, "true")

	if n := countLines(t, m, "~/project-setups"); n != 1 {
		t.Errorf("the Setup Script ran %d times for two Runs with nothing changed, want once", n)
	}
}

func TestChangingANamedFileReplaysTheSetupScript(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"deps.lock": "one\n", "README": "r\n"})
	m := p.machines[0]
	p.save(t, p.checkout, countingScript+"replay_on = [\"deps.lock\"]\n")
	p.mustRun(t, p.checkout, "true")

	write(t, p.checkout, "README", "changed\n")
	p.mustRun(t, p.checkout, "true")
	if n := countLines(t, m, "~/project-setups"); n != 1 {
		t.Fatalf("the Setup Script ran %d times after a file it doesn't name changed, want once", n)
	}

	write(t, p.checkout, "deps.lock", "two\n")
	p.mustRun(t, p.checkout, "true")
	if n := countLines(t, m, "~/project-setups"); n != 2 {
		t.Errorf("the Setup Script ran %d times after deps.lock changed, want twice", n)
	}
}

func TestANewMachineGetsTheSetupScriptBeforeItsFirstRun(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"a.txt": "a\n"})
	p.save(t, p.checkout, countingScript)
	setLoad(t, p.machines[0], 7)
	p.mustRun(t, p.checkout, "true")

	joined := harness.StartMachines(t, 1)[0]
	p.sender.Know(t, joined)
	setLoad(t, joined, 0)
	p.sender.AddMachine(t, p.ibx, joined)

	if got := p.mustRun(t, p.checkout, "hostname; cat ~/tools/made-by-setup"); got != joined.Name+"\ntool\n" {
		t.Errorf("the Run printed %q, want it on the new Machine %s after its Setup Script", got, joined.Name)
	}
}

func TestASharedSetupScriptRunsOncePerMachineForEveryProjectThatUsesIt(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"a.txt": "a\n"})
	m := p.machines[0]
	second := p.sender.NewCheckout(t, map[string]string{"b.txt": "b\n"})
	if exit, _, stderr := p.ibxIn(t, p.checkout, "echo ran >> ~/shared-setups\n", "setup", "share", "node"); exit != 0 {
		t.Fatalf("ibx setup share exited %d\n%s", exit, stderr)
	}
	p.save(t, p.checkout, "[setup]\nshared = [\"node\"]\n")
	p.save(t, second, "[setup]\nshared = [\"node\"]\n")

	p.mustRun(t, p.checkout, "true")
	p.mustRun(t, second, "true")

	if n := countLines(t, m, "~/shared-setups"); n != 1 {
		t.Errorf("the shared Setup Script ran %d times for two Projects on one Machine, want once", n)
	}
}

func TestAFailedSetupScriptReachesTheAgentAndKeepsTheMachineOutOfTheProject(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 2, map[string]string{"a.txt": "a\n"})
	broken, other := p.machines[0], p.machines[1]
	setLoad(t, broken, 0)
	setLoad(t, other, 7)
	p.save(t, p.checkout, "[setup]\nscript = \"\"\"\nif [ \"$(hostname)\" = "+broken.Name+" ]; then echo cannot find the compiler >&2; exit 3; fi\n\"\"\"\n")

	exit, stdout, stderr := p.ibxIn(t, p.checkout, "", "run", "echo the command ran")
	if exit != ibxFailure || !strings.Contains(stderr, "cannot find the compiler") || !strings.Contains(stderr, "exit code 3") {
		t.Fatalf("ibx run exited %d with stderr %q, want %d with the script's output and its exit code", exit, stderr, ibxFailure)
	}
	if strings.Contains(stdout, "the command ran") {
		t.Errorf("the command ran although its Setup Script failed")
	}

	if got := p.mustRun(t, p.checkout, "hostname"); got != other.Name+"\n" {
		t.Errorf("the next Run went to %q, want %s, since the Setup Script failed on %s", got, other.Name, broken.Name)
	}
	entries := readLog(t, p.sender, p.ibx)
	if reason := entries[len(entries)-1].Reason; !strings.Contains(reason, broken.Name+" can't take this Project's Runs") {
		t.Errorf("the logged reason %q doesn't say why %s was skipped", reason, broken.Name)
	}

	if exit, _, stderr := p.ibxIn(t, p.checkout, "", "setup", "retry"); exit != 0 {
		t.Fatalf("ibx setup retry exited %d\n%s", exit, stderr)
	}
	if exit, _, stderr := p.ibxIn(t, p.checkout, "", "run", "true"); exit != ibxFailure || !strings.Contains(stderr, "cannot find the compiler") {
		t.Errorf("after ibx setup retry, ibx run exited %d with stderr %q, want the script to run again on %s", exit, stderr, broken.Name)
	}
}

func TestASetupScriptFromSettingsIbxDidNotSaveDoesNotRun(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"a.txt": "a\n"})
	write(t, p.checkout, "ibx.toml", countingScript)

	exit, _, stderr := p.ibxIn(t, p.checkout, "", "run", "true")
	if exit != ibxFailure || !strings.Contains(stderr, "ibx approvals") {
		t.Errorf("ibx run exited %d with stderr %q, want %d and a pointer to ibx approvals", exit, stderr, ibxFailure)
	}
	if n := countLines(t, p.machines[0], "~/project-setups"); n != 0 {
		t.Errorf("the Setup Script from settings nobody approved ran %d times", n)
	}
}

func TestASetupScriptRunsOnAMachineWithARunLimitOfOne(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"a.txt": "a\n"})
	m := p.machines[0]
	if exit, stdout, stderr := p.ibxIn(t, p.checkout, "", "machine", "set", m.Name, "run_limit", "1"); exit != 0 {
		t.Fatalf("ibx machine set exited %d: %s%s", exit, stdout, stderr)
	}
	p.save(t, p.checkout, countingScript)

	if got := p.mustRun(t, p.checkout, "cat ~/tools/made-by-setup"); got != "tool\n" {
		t.Errorf("the Run printed %q, want the file the Setup Script made", got)
	}
}

func TestASetupScriptThatDoesntParseDoesNotRun(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"a.txt": "a\n"})
	p.save(t, p.checkout, "[setup]\nscript = \"\"\"\necho ran >> ~/project-setups\nif true; then\n/usr/bin/sudo apk add nodejs\n\"\"\"\n")

	exit, stdout, stderr := p.ibxIn(t, p.checkout, "", "run", "echo the command ran")
	if exit != ibxFailure || !strings.Contains(stderr, "can't read it as Bash") || strings.Contains(stdout, "the command ran") {
		t.Errorf("ibx run exited %d with stdout %q and stderr %q, want %d and a message that ibx can't read the script", exit, stdout, stderr, ibxFailure)
	}
	if n := countLines(t, p.machines[0], "~/project-setups"); n != 0 {
		t.Errorf("the Setup Script that doesn't parse ran %d times", n)
	}
}

const mirrorScript = `[setup]
script = """
echo ran >> ~/project-setups
mkdir -p deps && echo installed > deps/marker
"""
`

func TestEachWorktreesMirrorGetsTheFilesItsSetupScriptMakes(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{".gitignore": "deps/\n"})
	m := p.machines[0]
	p.save(t, p.checkout, mirrorScript)
	p.sender.Git(t, p.checkout, "add", "ibx.toml")
	p.sender.Git(t, p.checkout, "commit", "--quiet", "-m", "settings")
	worktree := p.checkout + "-feature"
	p.sender.Git(t, p.checkout, "worktree", "add", "--quiet", "-b", "feature", worktree)

	for _, dir := range []string{p.checkout, worktree, p.checkout} {
		if got := p.mustRun(t, dir, "cat deps/marker"); got != "installed\n" {
			t.Errorf("a Run in %s printed %q, want the file its Mirror's Setup Script made", dir, got)
		}
	}
	if n := countLines(t, m, "~/project-setups"); n != 2 {
		t.Errorf("the Setup Script ran %d times for two worktrees on one Machine, want once in each Mirror", n)
	}
}

func TestAMirrorCopiedAgainGetsTheSetupScriptAgain(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{".gitignore": "deps/\n"})
	m := p.machines[0]
	other := p.sender.NewCheckout(t, map[string]string{"b.txt": "b\n"})
	p.save(t, p.checkout, mirrorScript)
	start := time.Now()
	p.mustRun(t, p.checkout, "true")

	setReadings(t, m, map[string]any{"now": start.Add(15 * 24 * time.Hour)})
	p.mustRun(t, other, "true")
	if hasMirror(t, m, p.checkout) {
		t.Fatalf("the Mirror of %s is still on the Machine after 15 days unused", p.checkout)
	}

	if got := p.mustRun(t, p.checkout, "cat deps/marker"); got != "installed\n" {
		t.Errorf("the Run in the Mirror copied again printed %q, want the file its Setup Script made", got)
	}
}
