package main_test

import (
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

const (
	projectSecret  = "postgres://app:s3cr3t-9b2e@db.internal/app"
	hiddenSecret   = "[hidden Project Secret DB_URL]"
	secretSettings = "[commands.\"sh show.sh\"]\nsecrets = [\"DB_URL\"]\n\n[commands.\"cat .env\"]\nwithheld = [\".env\"]\n"
	showScript     = `hostname
printenv DB_URL | rev
printenv DB_URL
v=$(printenv DB_URL)
printf '%s' "${v%"${v#?????}"}"
sleep 0.3
printf '%s\n' "${v#?????}"
`
)

func reversed(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

func (p *setupPool) inTerminal(t *testing.T, args []string, steps ...string) (int, string) {
	t.Helper()
	cmd := p.sender.Command(p.ibx, args...)
	cmd.Dir = p.checkout
	term := harness.StartInTerminal(t, cmd)
	for i := 0; i+1 < len(steps); i += 2 {
		term.WaitFor(t, steps[i])
		term.Type(t, steps[i+1]+"\n")
	}
	exit, output, err := term.Wait()
	if err != nil {
		t.Fatal(err)
	}
	return exit, output
}

func assertSecretNowhere(t *testing.T, p *setupPool, places ...string) {
	t.Helper()
	for _, m := range p.machines {
		if files := m.FilesContaining(t, projectSecret); len(files) > 0 {
			t.Errorf("the Project Secret is on the disk of %s in %q", m.Name, files)
		}
	}
	if files := p.sender.FilesContaining(t, projectSecret); len(files) > 0 {
		t.Errorf("the Project Secret is on the Sender's disk in %q", files)
	}
	_, log, _ := p.ibxIn(t, p.checkout, "", "log")
	for _, text := range append(places, log) {
		if strings.Contains(text, projectSecret) {
			t.Errorf("the Project Secret shows in %q", text)
		}
	}
}

func wantShown(t *testing.T, machine, output string) {
	t.Helper()
	if !strings.HasPrefix(output, machine+"\n") {
		t.Errorf("the Run printed %q, want it on %s", output, machine)
	}
	if !strings.Contains(output, reversed(projectSecret)) {
		t.Errorf("the Run printed %q, want the Project Secret in its environment, reversed so ibx can't hide it", output)
	}
	if n := strings.Count(output, hiddenSecret); n != 2 {
		t.Errorf("the Run printed %q, want the Project Secret hidden twice, once whole and once written in two pieces", output)
	}
}

func TestAProjectSecretReachesRunsOnAllowedMachinesOnlyAndNeverTheirDisks(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 2, map[string]string{"show.sh": showScript, ".gitignore": ".env\n"})
	write(t, p.checkout, ".env", "TOKEN=withheld-file\n")
	allowed, rented := p.machines[0], p.machines[1]
	p.sender.UseKeyring(harness.StartKeyring(t))
	p.save(t, p.checkout, secretSettings)
	setLoad(t, allowed, 6)
	setLoad(t, rented, 0)

	exit, output := p.inTerminal(t, []string{"secret", "set", "DB_URL"}, "DB_URL", projectSecret)
	if exit != 0 || !strings.Contains(output, "Saved") || strings.Contains(output, projectSecret) {
		t.Fatalf("ibx secret set exited %d, want 0, Saved, and no echo:\n%s", exit, output)
	}
	if exit, stdout, stderr := p.ibxIn(t, p.checkout, "", "secret", "list"); exit != 0 || !strings.Contains(stdout, "DB_URL") || !strings.Contains(stdout, "sh show.sh") {
		t.Errorf("ibx secret list exited %d with %q %q, want DB_URL and the command that needs it", exit, stdout, stderr)
	}

	for _, command := range []string{"sh show.sh", "cat .env"} {
		exit, stdout, stderr := p.ibxIn(t, p.checkout, "", "run", command)
		if exit != ibxFailure || !strings.Contains(stderr, rented.Name+" isn't allowed") || !strings.Contains(stderr, "ibx permission allow") {
			t.Errorf("%s with no Machine allowed exited %d with stderr %q, want %d and the reason to wait", command, exit, stderr, ibxFailure)
		}
		if stdout != "" {
			t.Errorf("%s ran with no Machine allowed: %q", command, stdout)
		}
	}

	if exit, output := p.inTerminal(t, []string{"permission", "allow", allowed.Name}, "[y/N]", "y"); exit != 0 {
		t.Fatalf("ibx permission allow exited %d:\n%s", exit, output)
	}
	exit, stdout, stderr := p.ibxIn(t, p.checkout, "", "run", "sh show.sh")
	if exit != 0 {
		t.Fatalf("ibx run exited %d\nstdout %q\nstderr %q", exit, stdout, stderr)
	}
	wantShown(t, allowed.Name, stdout)
	if got := p.mustRun(t, p.checkout, "cat .env"); got != "TOKEN=withheld-file\n" {
		t.Errorf("the Run that needs .env printed %q, want the Withheld File from the allowed Machine", got)
	}
	if got := p.mustRun(t, p.checkout, "hostname; printenv DB_URL || echo none"); got != rented.Name+"\nnone\n" {
		t.Errorf("a command that needs no Project Secret printed %q, want it on %s without the secret", got, rented.Name)
	}
	assertSecretNowhere(t, p, stdout, stderr)

	if exit, stdout, _ := p.ibxIn(t, p.checkout, "", "secret", "delete", "DB_URL"); exit != 0 || !strings.Contains(stdout, "Deleted") {
		t.Fatalf("ibx secret delete exited %d: %q", exit, stdout)
	}
	if exit, _, stderr := p.ibxIn(t, p.checkout, "", "run", "sh show.sh"); exit != ibxFailure || !strings.Contains(stderr, "ibx secret set DB_URL") {
		t.Errorf("after deleting the Project Secret, ibx run exited %d with stderr %q, want %d naming `ibx secret set DB_URL`", exit, stderr, ibxFailure)
	}
}

func TestWithoutAKeyringIbxAsksForAProjectSecretEachTime(t *testing.T) {
	t.Parallel()
	p := newSetupPool(t, 1, map[string]string{"show.sh": showScript})
	m := p.machines[0]
	p.save(t, p.checkout, secretSettings)
	if exit, output := p.inTerminal(t, []string{"permission", "allow", m.Name}, "[y/N]", "y"); exit != 0 {
		t.Fatalf("ibx permission allow exited %d:\n%s", exit, output)
	}

	if exit, output := p.inTerminal(t, []string{"secret", "set", "DB_URL"}); exit != ibxFailure || !strings.Contains(output, "asks for it each time") {
		t.Errorf("ibx secret set without a keyring exited %d, want %d saying ibx asks each time:\n%s", exit, ibxFailure, output)
	}
	if exit, _, stderr := p.ibxIn(t, p.checkout, "", "run", "sh show.sh"); exit != ibxFailure || !strings.Contains(stderr, "interactive terminal") {
		t.Errorf("ibx run without a terminal exited %d with stderr %q, want %d asking for a terminal", exit, stderr, ibxFailure)
	}
	for range 2 {
		exit, output := p.inTerminal(t, []string{"run", "sh show.sh"}, "DB_URL", projectSecret)
		if exit != 0 || !strings.Contains(output, "never saves them in a file") {
			t.Errorf("ibx run in a terminal exited %d, want 0 and a note that ibx asks each time:\n%s", exit, output)
		}
		output = strings.ReplaceAll(output, "\r\n", "\n")
		wantShown(t, m.Name, output[max(0, strings.Index(output, m.Name+"\n")):])
		assertSecretNowhere(t, p, output)
	}
}
