package main_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

const secretValue = "ibx-test-secret-6f1d"

const machineMirrors = "~/.local/state/ibx-dev/mirrors"

func (s returnedSetup) machineHolds(t *testing.T, dir, text string) string {
	t.Helper()
	return strings.TrimSpace(s.machine.Exec(t, "grep -rlF "+text+" "+dir+" 2>/dev/null || true"))
}

func TestWithheldFilesStayOnTheSenderAndTheRunNamesThem(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{
		".gitignore":      ".env*\n!.env.example\n",
		".env.example":    "TOKEN=\n",
		"ibx.toml":        "withheld = [\"keys\"]\n",
		"keys/deploy.key": secretValue + "\n",
		"code.txt":        "code\n",
	})
	write(t, s.checkout, ".env", "TOKEN="+secretValue+"\n")
	write(t, s.checkout, "sub.env.txt", "not withheld\n")

	exit, stdout, stderr := s.run(t, "ls -A; cat .env.example")

	want := ".env.example\n.git\n.gitignore\ncode.txt\nibx.toml\nsub.env.txt\nTOKEN=\n"
	if exit != 0 || stdout != want {
		t.Errorf("exited %d with stdout %q, want 0 and %q\nstderr %q", exit, stdout, want, stderr)
	}
	if !hasIBXPrefix(stderr) || !strings.Contains(stderr, ".env") || !strings.Contains(stderr, "keys/deploy.key") || !strings.Contains(stderr, "ibx permission allow "+s.machine.Name) {
		t.Errorf("stderr %q, want an ibx message naming .env and keys/deploy.key and the command that allows them", stderr)
	}
	if found := s.machineHolds(t, "~", secretValue); found != "" {
		t.Errorf("the Machine holds the secret in %s", found)
	}

	t.Run("and a Run's own versions never come back", func(t *testing.T) {
		s.mustRun(t, "echo TOKEN=run > .env; mkdir -p keys; echo run > keys/deploy.key; echo run > .env.local; echo run > keys/new.key")
		wantContent(t, s.checkout, ".env", "TOKEN="+secretValue+"\n")
		wantContent(t, s.checkout, "keys/deploy.key", secretValue+"\n")
		wantMissing(t, s.checkout, ".env.local")
		wantMissing(t, s.checkout, "keys/new.key")
	})
}

func (s returnedSetup) permission(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	cmd := s.sender.Command(s.ibx, append([]string{"permission"}, args...)...)
	cmd.Dir = dir
	return run(t, cmd)
}

func (s returnedSetup) allowInTerminal(t *testing.T, dir, answer string) (int, string) {
	t.Helper()
	cmd := s.sender.Command(s.ibx, "permission", "allow", s.machine.Name)
	cmd.Dir = dir
	term := harness.StartInTerminal(t, cmd)
	term.Type(t, answer+"\n")
	exit, output, err := term.Wait()
	if err != nil {
		t.Fatal(err)
	}
	return exit, output
}

func TestAPersonAllowsWithheldFilesForAProjectOnAMachine(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{".gitignore": ".env\n", "code.txt": "code\n"})
	write(t, s.checkout, ".env", "TOKEN="+secretValue+"\n")
	worktree := filepath.Join(filepath.Dir(s.checkout), "worktree-"+filepath.Base(s.checkout))
	s.sender.Git(t, s.checkout, "worktree", "add", "--quiet", "-b", "other", worktree)
	write(t, worktree, ".env", "TOKEN=worktree\n")

	t.Run("an agent without a terminal is told the command a person runs", func(t *testing.T) {
		exit, _, stderr := s.permission(t, s.checkout, "allow", s.machine.Name)
		if exit != ibxFailure || !hasIBXPrefix(stderr) || !strings.Contains(stderr, "ibx permission allow "+s.machine.Name) {
			t.Errorf("exited %d with stderr %q, want %d and a message naming `ibx permission allow %s`", exit, stderr, ibxFailure, s.machine.Name)
		}
		_, stdout, _ := s.run(t, "cat .env 2>/dev/null || echo missing")
		if stdout != "missing\n" {
			t.Errorf("the Run read %q from .env, want it missing", stdout)
		}
	})

	t.Run("a person who says no gives nothing", func(t *testing.T) {
		exit, output := s.allowInTerminal(t, s.checkout, "n")
		if exit != 0 {
			t.Errorf("exited %d\n%s", exit, output)
		}
		_, stdout, _ := s.run(t, "cat .env 2>/dev/null || echo missing")
		if stdout != "missing\n" {
			t.Errorf("the Run read %q from .env, want it missing", stdout)
		}
	})

	t.Run("a person who says yes allows every Checkout of the Project", func(t *testing.T) {
		exit, output := s.allowInTerminal(t, s.checkout, "y")
		if exit != 0 || !strings.Contains(output, ".env") {
			t.Fatalf("exited %d with output %q, want 0 and the Withheld Files named", exit, output)
		}
		exit, stdout, stderr := s.run(t, "cat .env")
		if exit != 0 || stdout != "TOKEN="+secretValue+"\n" || stderr != "" {
			t.Errorf("exited %d with stdout %q and stderr %q, want the Sender's .env and no message", exit, stdout, stderr)
		}
		cmd := s.sender.Command(s.ibx, "run", "cat .env")
		cmd.Dir = worktree
		exit, stdout, stderr = run(t, cmd)
		if exit != 0 || stdout != "TOKEN=worktree\n" || stderr != "" {
			t.Errorf("in the worktree: exited %d with stdout %q and stderr %q, want the worktree's .env and no message", exit, stdout, stderr)
		}
		_, list, _ := s.permission(t, s.checkout, "list")
		if !strings.Contains(list, s.machine.Name) {
			t.Errorf("ibx permission list printed %q, want it to name %s", list, s.machine.Name)
		}

		s.mustRun(t, "echo TOKEN=run > .env; rm -f .env")
		wantContent(t, s.checkout, ".env", "TOKEN="+secretValue+"\n")
	})

	t.Run("withdrawing deletes the copies from the Machine", func(t *testing.T) {
		s.mustRun(t, "true")
		cmd := s.sender.Command(s.ibx, "run", "true")
		cmd.Dir = worktree
		run(t, cmd)
		if s.machineHolds(t, machineMirrors, secretValue) == "" {
			t.Fatal("the Machine never got the allowed .env")
		}
		exit, stdout, stderr := s.permission(t, s.checkout, "withdraw", s.machine.Name)
		if exit != 0 {
			t.Fatalf("exited %d\nstdout %q\nstderr %q", exit, stdout, stderr)
		}
		if found := s.machineHolds(t, machineMirrors, secretValue); found != "" {
			t.Errorf("the Machine still holds the secret in %s", found)
		}
		if found := s.machineHolds(t, machineMirrors, "TOKEN=worktree"); found != "" {
			t.Errorf("the Machine still holds the worktree's .env in %s", found)
		}
		exit, stdout, stderr = s.run(t, "cat .env 2>/dev/null || echo missing")
		if exit != 0 || stdout != "missing\n" || !strings.Contains(stderr, ".env") {
			t.Errorf("exited %d with stdout %q and stderr %q, want .env missing and named", exit, stdout, stderr)
		}
	})
}

func TestAFileTheProjectStartsWithholdingLeavesTheMachine(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{"keys/deploy.key": secretValue + "\n"})
	s.mustRun(t, "true")
	if s.machineHolds(t, machineMirrors, secretValue) == "" {
		t.Fatal("the Machine never got keys/deploy.key")
	}

	write(t, s.checkout, "ibx.toml", "withheld = [\"keys\"]\n")
	exit, stdout, stderr := s.run(t, "cat keys/deploy.key 2>/dev/null || echo missing")

	if exit != 0 || stdout != "missing\n" || !strings.Contains(stderr, "keys/deploy.key") {
		t.Errorf("exited %d with stdout %q and stderr %q, want keys/deploy.key missing and named", exit, stdout, stderr)
	}
	if found := s.machineHolds(t, machineMirrors, secretValue); found != "" {
		t.Errorf("the Machine still holds the secret in %s", found)
	}
	wantContent(t, s.checkout, "keys/deploy.key", secretValue+"\n")
}
