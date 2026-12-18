package main_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

const (
	sudoPassword = "sudo-pw-7f3a9c"
	sudoCommand  = `sudo sh -c 'cat /proc/[0-9]*/cmdline > /root/cmdlines; id -u >> /root/ran-as'`
	sudoScript   = "[setup]\nreplay_on = [\"deps.lock\"]\nscript = '''\necho before sudo\n" + sudoCommand + "\n'''\n"
)

var sudoApproval = regexp.MustCompile(`sudo-[0-9a-f]{12}`)

func (p *setupPool) waitingSudo(t *testing.T) string {
	t.Helper()
	_, out, _ := p.ibxIn(t, p.checkout, "", "approvals")
	return sudoApproval.FindString(out)
}

type sudoAnswers struct {
	approve  string
	password string
	save     string
}

func (p *setupPool) approveSudo(t *testing.T, id string, a sudoAnswers) string {
	t.Helper()
	cmd := p.sender.Command(p.ibx, "approve", id)
	cmd.Dir = p.checkout
	term := harness.StartInTerminal(t, cmd)
	term.WaitFor(t, "[y/a/N]")
	term.Type(t, a.approve+"\n")
	if a.password != "" {
		term.WaitFor(t, "sudo password on")
		term.Type(t, a.password+"\n")
	}
	if a.save != "" {
		term.WaitFor(t, "[Y/n]")
		term.Type(t, a.save+"\n")
	}
	exit, output, err := term.Wait()
	if err != nil || exit != 0 {
		t.Fatalf("ibx approve %s exited %d: %v\n%s", id, exit, err, output)
	}
	return output
}

func (p *setupPool) runInTerminal(t *testing.T, command, password string) (int, string) {
	t.Helper()
	cmd := p.sender.Command(p.ibx, "run", command)
	cmd.Dir = p.checkout
	term := harness.StartInTerminal(t, cmd)
	term.WaitFor(t, "sudo password on")
	term.Type(t, password+"\n")
	exit, output, err := term.Wait()
	if err != nil {
		t.Fatal(err)
	}
	return exit, output
}

func (p *setupPool) replay(t *testing.T, content string) {
	t.Helper()
	write(t, p.checkout, "deps.lock", content)
}

func assertNoPasswordAnywhere(t *testing.T, p *setupPool) {
	t.Helper()
	for _, m := range p.machines {
		if files := m.FilesContaining(t, sudoPassword); len(files) > 0 {
			t.Errorf("the sudo password is on the disk of %s in %q", m.Name, files)
		}
		if cmdlines := m.ExecAsRoot(t, "cat /root/cmdlines 2>/dev/null || true"); strings.Contains(cmdlines, sudoPassword) {
			t.Errorf("the sudo password was in a command line on %s", m.Name)
		}
	}
	if files := p.sender.FilesContaining(t, sudoPassword); len(files) > 0 {
		t.Errorf("the sudo password is on the Sender's disk in %q", files)
	}
}

func TestASudoCommandRunsAfterAPersonApprovesItAndTheKeyringKeepsThePassword(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"deps.lock": "one\n"})
	m := p.machines[0]
	m.RequireSudoPassword(t, sudoPassword)
	p.sender.UseKeyring(harness.StartKeyring(t))
	p.save(t, p.checkout, sudoScript)

	exit, stdout, stderr := p.ibxIn(t, p.checkout, "", "run", "echo the command ran")
	if exit != ibxFailure || !strings.Contains(stderr, "`"+sudoCommand+"`") || !strings.Contains(stderr, "ibx approve") {
		t.Fatalf("ibx run exited %d with stderr %q, want %d naming the sudo command and how to approve it", exit, stderr, ibxFailure)
	}
	if strings.Contains(stdout, "the command ran") || m.ExecAsRoot(t, "cat /root/ran-as 2>/dev/null || true") != "" {
		t.Fatal("something ran before the sudo command was approved")
	}
	id := p.waitingSudo(t)
	if id == "" || !strings.Contains(stderr, id) {
		t.Fatalf("ibx approvals lists no sudo command, or not the one ibx run named:\n%s", stderr)
	}

	output := p.approveSudo(t, id, sudoAnswers{approve: "y", password: sudoPassword, save: "y"})
	for _, want := range []string{sudoCommand, "keyring", "any program running as you can read it", "Saved"} {
		if !strings.Contains(output, want) {
			t.Errorf("ibx approve didn't show %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, sudoPassword) {
		t.Errorf("the terminal echoed the password:\n%s", output)
	}

	if got := p.mustRun(t, p.checkout, "echo the command ran"); got != "the command ran\n" {
		t.Errorf("the Run printed %q after the approval", got)
	}
	p.replay(t, "two\n")
	p.mustRun(t, p.checkout, "true")
	if got := m.ExecAsRoot(t, "cat /root/ran-as"); got != "0\n0\n" {
		t.Errorf("the approved sudo command ran as %q, want root twice: once, and again on replay without asking", got)
	}
	assertNoPasswordAnywhere(t, p)

	if exit, stdout, stderr := p.ibxIn(t, p.checkout, "", "sudo", "forget", m.Name); exit != 0 || !strings.Contains(stdout, "Deleted") {
		t.Fatalf("ibx sudo forget exited %d: %s%s", exit, stdout, stderr)
	}
	p.replay(t, "three\n")
	if exit, _, stderr := p.ibxIn(t, p.checkout, "", "run", "true"); exit != ibxFailure || !strings.Contains(stderr, "ibx sudo password "+m.Name) {
		t.Errorf("after forgetting the password, ibx run exited %d with stderr %q, want %d asking for the password", exit, stderr, ibxFailure)
	}

	term := harness.StartInTerminal(t, p.sender.Command(p.ibx, "sudo", "password", m.Name))
	term.WaitFor(t, "sudo password on")
	term.Type(t, sudoPassword+"\n")
	term.WaitFor(t, "[Y/n]")
	term.Type(t, "\n")
	if exit, output, err := term.Wait(); err != nil || exit != 0 || !strings.Contains(output, "Saved") {
		t.Fatalf("ibx sudo password exited %d: %v\n%s", exit, err, output)
	}
	p.mustRun(t, p.checkout, "true")
	if got := m.ExecAsRoot(t, "cat /root/ran-as"); got != "0\n0\n0\n" {
		t.Errorf("the sudo command ran as %q, want root a third time with the password saved again", got)
	}
}

func TestDecliningToSaveTheSudoPasswordKeepsItOutOfTheKeyring(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"deps.lock": "one\n"})
	m := p.machines[0]
	m.RequireSudoPassword(t, sudoPassword)
	p.sender.UseKeyring(harness.StartKeyring(t))
	p.save(t, p.checkout, sudoScript)
	p.ibxIn(t, p.checkout, "", "run", "true")

	output := p.approveSudo(t, p.waitingSudo(t), sudoAnswers{approve: "y", password: sudoPassword, save: "n"})
	if !strings.Contains(output, "Not saved") {
		t.Errorf("ibx approve didn't confirm that it saved nothing:\n%s", output)
	}
	if exit, _, stderr := p.ibxIn(t, p.checkout, "", "run", "true"); exit != ibxFailure || !strings.Contains(stderr, "isn't saved") {
		t.Errorf("ibx run exited %d with stderr %q, want %d saying the password isn't saved", exit, stderr, ibxFailure)
	}
}

func TestOneApprovalCoversEveryMachineIncludingLaterOnes(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"deps.lock": "one\n"})
	first := p.machines[0]
	first.AllowSudoWithoutPassword(t)
	p.save(t, p.checkout, sudoScript)
	p.ibxIn(t, p.checkout, "", "run", "true")

	p.approveSudo(t, p.waitingSudo(t), sudoAnswers{approve: "a"})
	p.mustRun(t, p.checkout, "true")

	joined := harness.StartMachines(t, 1)[0]
	joined.AllowSudoWithoutPassword(t)
	p.sender.Know(t, joined)
	setLoad(t, first, 7)
	setLoad(t, joined, 0)
	p.sender.AddMachine(t, p.ibx, joined)

	if got := p.mustRun(t, p.checkout, "hostname"); got != joined.Name+"\n" {
		t.Errorf("the Run printed %q, want it on the new Machine %s without another approval", got, joined.Name)
	}
	if got := joined.ExecAsRoot(t, "cat /root/ran-as"); got != "0\n" {
		t.Errorf("the sudo command ran as %q on the new Machine, want root once", got)
	}
}

func TestWithoutAKeyringIbxAsksForTheSudoPasswordEachTime(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"deps.lock": "one\n"})
	m := p.machines[0]
	m.RequireSudoPassword(t, sudoPassword)
	p.save(t, p.checkout, sudoScript)
	p.ibxIn(t, p.checkout, "", "run", "true")

	output := p.approveSudo(t, p.waitingSudo(t), sudoAnswers{approve: "y", password: sudoPassword})
	if !strings.Contains(output, "asks for it each time") || !strings.Contains(output, "never saves it in a file") {
		t.Errorf("ibx approve didn't say it asks each time without a keyring:\n%s", output)
	}
	if exit, _, stderr := p.ibxIn(t, p.checkout, "", "run", "true"); exit != ibxFailure || !strings.Contains(stderr, "interactive terminal") {
		t.Errorf("ibx run without a terminal exited %d with stderr %q, want %d asking for a terminal", exit, stderr, ibxFailure)
	}
	if exit, output := p.runInTerminal(t, "echo the command ran", sudoPassword); exit != 0 || !strings.Contains(output, "the command ran") {
		t.Errorf("ibx run in a terminal exited %d:\n%s", exit, output)
	}
	p.replay(t, "two\n")
	if exit, output := p.runInTerminal(t, "true", sudoPassword); exit != 0 {
		t.Errorf("ibx run in a terminal didn't ask again on replay, or failed: exit %d\n%s", exit, output)
	}
	if got := m.ExecAsRoot(t, "cat /root/ran-as"); got != "0\n0\n" {
		t.Errorf("the sudo command ran as %q, want root twice", got)
	}
	assertNoPasswordAnywhere(t, p)
}

func TestAKeyringThatStaysLockedCountsAsNoKeyring(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"deps.lock": "one\n"})
	p.machines[0].RequireSudoPassword(t, sudoPassword)
	p.sender.UseKeyring(harness.StartLockedKeyring(t))
	p.save(t, p.checkout, sudoScript)
	p.ibxIn(t, p.checkout, "", "run", "true")

	output := p.approveSudo(t, p.waitingSudo(t), sudoAnswers{approve: "y", password: sudoPassword})
	if !strings.Contains(output, "asks for it each time") || !strings.Contains(output, "never saves it in a file") {
		t.Errorf("ibx approve didn't say it asks each time with a locked keyring:\n%s", output)
	}
	assertNoPasswordAnywhere(t, p)
}

const bypassScript = "[setup]\nscript = '''\n" + `sudo sh -c 'id -u >> /root/ran-as'
\sudo -A sh -c 'echo escaped >> /root/ran-as' || true
eval "sudo -A sh -c 'echo evaluated >> /root/ran-as'" || true
run() { "$@"; }
run sudo -A sh -c 'echo wrapped >> /root/ran-as' || true
` + "'''\n"

func TestOnlyTheApprovedSudoCommandsGetThePassword(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, nil)
	m := p.machines[0]
	m.RequireSudoPassword(t, sudoPassword)
	p.sender.UseKeyring(harness.StartKeyring(t))
	p.save(t, p.checkout, bypassScript)
	p.ibxIn(t, p.checkout, "", "run", "true")

	answers := sudoAnswers{approve: "y", password: sudoPassword, save: "y"}
	for id := p.waitingSudo(t); id != ""; id = p.waitingSudo(t) {
		p.approveSudo(t, id, answers)
		answers = sudoAnswers{approve: "y"}
	}
	p.mustRun(t, p.checkout, "true")
	if got := m.ExecAsRoot(t, "cat /root/ran-as"); got != "0\n" {
		t.Errorf("root ran %q, want only the approved sudo command, which prints 0", got)
	}
	assertNoPasswordAnywhere(t, p)
}

func TestACachedSudoCredentialDoesntStandInForThePassword(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"deps.lock": "one\n"})
	m := p.machines[0]
	m.RequireSudoPassword(t, sudoPassword)
	m.ExecAsRoot(t, "echo 'Defaults timestamp_type=global' > /etc/sudoers.d/global-cache && chmod 440 /etc/sudoers.d/global-cache")
	m.Exec(t, "echo "+sudoPassword+" | sudo -S -p '' -v")
	p.sender.UseKeyring(harness.StartKeyring(t))
	p.save(t, p.checkout, sudoScript)
	p.ibxIn(t, p.checkout, "", "run", "true")

	p.approveSudo(t, p.waitingSudo(t), sudoAnswers{approve: "y", password: sudoPassword, save: "y"})
	m.Exec(t, "echo "+sudoPassword+" | sudo -S -p '' -v")
	p.mustRun(t, p.checkout, "true")
	if got := m.ExecAsRoot(t, "cat /root/ran-as"); got != "0\n" {
		t.Errorf("the approved sudo command ran as %q, want root", got)
	}
}

func TestAFailedSetupScriptThatPrintsItsVariablesDoesntShowTheSudoPassword(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, nil)
	m := p.machines[0]
	m.RequireSudoPassword(t, sudoPassword)
	p.sender.UseKeyring(harness.StartKeyring(t))
	p.save(t, p.checkout, "[setup]\nscript = '''\nset\n"+sudoCommand+"\nfalse\n'''\n")
	p.ibxIn(t, p.checkout, "", "run", "true")
	p.approveSudo(t, p.waitingSudo(t), sudoAnswers{approve: "y", password: sudoPassword, save: "y"})

	exit, _, stderr := p.ibxIn(t, p.checkout, "", "run", "true")
	if exit != ibxFailure || !strings.Contains(stderr, "failed with exit code 1") {
		t.Fatalf("ibx run exited %d with stderr %q, want %d for the failed Setup Script", exit, stderr, ibxFailure)
	}
	if got := m.ExecAsRoot(t, "cat /root/ran-as"); got != "0\n" {
		t.Errorf("the approved sudo command ran as %q, want root", got)
	}
	if strings.Contains(stderr, sudoPassword) || !strings.Contains(stderr, "[hidden sudo password]") {
		t.Errorf("the script's output reached the agent with the password, or without its hidden form:\n%s", stderr)
	}
	assertNoPasswordAnywhere(t, p)
}

func TestASetupScriptEndingInAFailingSudoCommandWithoutErrexitFails(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, nil)
	m := p.machines[0]
	m.RequireSudoPassword(t, sudoPassword)
	p.sender.UseKeyring(harness.StartKeyring(t))
	p.save(t, p.checkout, "[setup]\nscript = '''\nset +e\nsudo sh -c 'id -u >> /root/ran-as; exit 3'\n'''\n")
	p.ibxIn(t, p.checkout, "", "run", "true")
	p.approveSudo(t, p.waitingSudo(t), sudoAnswers{approve: "y", password: sudoPassword, save: "y"})

	for range 2 {
		exit, _, stderr := p.ibxIn(t, p.checkout, "", "run", "true")
		if exit != ibxFailure || !strings.Contains(stderr, "with exit code 3") {
			t.Fatalf("ibx run exited %d with stderr %q, want %d for the failed Setup Script", exit, stderr, ibxFailure)
		}
	}
	if got := m.ExecAsRoot(t, "cat /root/ran-as"); got != "0\n" {
		t.Errorf("the approved sudo command ran as %q, want root once", got)
	}
}
