package main_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

type pathsSetup struct {
	ibx    string
	m      *harness.Machine
	sender *harness.Sender
}

func newPathsSetup(t *testing.T) pathsSetup {
	ibx := harness.BuildIBX(t, "")
	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)
	if out, err := sender.Command(ibx, "machine", "add", m.Name).CombinedOutput(); err != nil {
		t.Fatalf("ibx machine add: %v\n%s", err, out)
	}
	return pathsSetup{ibx: ibx, m: m, sender: sender}
}

func (s pathsSetup) run(t *testing.T, dir, command string) (int, string, string) {
	t.Helper()
	cmd := s.sender.Command(s.ibx, "run", command)
	cmd.Dir = dir
	return run(t, cmd)
}

func (s pathsSetup) here(t *testing.T, dir, command string) string {
	t.Helper()
	cmd := s.sender.Command("bash", "-c", command)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s on the Sender: %v\n%s", command, err, out)
	}
	return string(out)
}

func TestPathsInARunAreTheSendersPaths(t *testing.T) {
	s := newPathsSetup(t)
	checkout := s.sender.NewCheckout(t, map[string]string{
		"pkg/lib/lib.txt": "in a subfolder\n",
	})
	sub := filepath.Join(checkout, "pkg", "lib")

	t.Run("an absolute path into the Checkout works", func(t *testing.T) {
		exit, stdout, stderr := s.run(t, checkout, "cat "+sub+"/lib.txt && cd '"+sub+"' && cat lib.txt")
		if want := "in a subfolder\nin a subfolder\n"; exit != 0 || stdout != want {
			t.Errorf("exited %d with stdout %q, want 0 and %q\nstderr %q", exit, stdout, want, stderr)
		}
	})

	t.Run("output names the Sender's paths", func(t *testing.T) {
		exit, stdout, stderr := s.run(t, sub, "pwd; realpath lib.txt; echo \"$PWD/x\"")
		want := sub + "\n" + sub + "/lib.txt\n" + sub + "/x\n"
		if exit != 0 || stdout != want {
			t.Errorf("exited %d with stdout %q, want 0 and %q\nstderr %q", exit, stdout, want, stderr)
		}
	})

	t.Run("standard error names the Sender's paths", func(t *testing.T) {
		_, _, stderr := s.run(t, checkout, "ls \"$PWD/missing\"")
		if !strings.Contains(stderr, checkout+"/missing") || strings.Contains(stderr, ".local/state") {
			t.Errorf("stderr %q, want it to name %s/missing and no Mirror folder", stderr, checkout)
		}
	})

	t.Run("long output names the Sender's paths throughout", func(t *testing.T) {
		exit, stdout, stderr := s.run(t, checkout, "for i in $(seq 20000); do echo \"$PWD/$i\"; done")
		lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
		if exit != 0 || len(lines) != 20000 {
			t.Fatalf("exited %d with %d lines, want 0 and 20000\nstderr %q", exit, len(lines), stderr)
		}
		for i, line := range lines {
			if want := checkout + "/" + strconv.Itoa(i+1); line != want {
				t.Fatalf("line %d is %q, want %q", i+1, line, want)
			}
		}
	})
}

func TestGitReadsInARunMatchTheSender(t *testing.T) {
	s := newPathsSetup(t)
	checkout := s.sender.NewCheckout(t, map[string]string{
		"a.txt":      "first\n",
		"b.txt":      "second\n",
		".gitignore": "ignored.txt\n",
	})
	s.sender.Git(t, checkout, "switch", "--quiet", "--create", "feature")
	write(t, checkout, "a.txt", "changed on feature\n")
	s.sender.Git(t, checkout, "commit", "--quiet", "--all", "--message", "change a on feature")
	write(t, checkout, "b.txt", "changed, not committed\n")
	write(t, checkout, "new.txt", "untracked\n")
	write(t, checkout, "ignored.txt", "ignored\n")
	incoming := filepath.Join(checkout, ".git", "objects", "incoming-test")
	if err := os.MkdirAll(incoming, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, incoming, "partial", "half an object\n")

	for _, command := range []string{
		"git status",
		"git log --oneline --all",
		"git diff main",
		"git diff main...",
		"git diff --stat main -- a.txt",
		"git branch --show-current",
	} {
		t.Run(command, func(t *testing.T) {
			want := s.here(t, checkout, command)
			exit, stdout, stderr := s.run(t, checkout, command)
			if exit != 0 || stdout != want {
				t.Errorf("exited %d with stdout\n%s\nwant 0 and\n%s\nstderr %q", exit, stdout, want, stderr)
			}
		})
	}

	t.Run("git's temporary object folders stay on the Sender", func(t *testing.T) {
		if got := s.m.Exec(t, "find ~ -name 'incoming-test*'"); got != "" {
			t.Errorf("the Machine holds %q", got)
		}
	})

	t.Run("a commit made in the Mirror doesn't come back", func(t *testing.T) {
		before := s.here(t, checkout, "git log --oneline")
		exit, _, stderr := s.run(t, checkout, "git -c user.name=r -c user.email=r@ibx.invalid commit --quiet --all --message 'made in the Mirror'")
		if exit != 0 {
			t.Fatalf("git commit in the Run exited %d\nstderr %q", exit, stderr)
		}
		if after := s.here(t, checkout, "git log --oneline"); after != before {
			t.Errorf("the Sender's log changed from\n%s\nto\n%s", before, after)
		}
		if _, stdout, _ := s.run(t, checkout, "git log --oneline"); stdout != before {
			t.Errorf("the next Run's log is\n%s\nwant the Sender's\n%s", stdout, before)
		}
	})
}

func TestEachWorktreeIsItsOwnCheckout(t *testing.T) {
	s := newPathsSetup(t)
	primary := s.sender.NewCheckout(t, map[string]string{"shared.txt": "shared\n"})
	worktrees := map[string]string{}
	for _, name := range []string{"a", "b"} {
		dir := primary + "-" + name
		s.sender.Git(t, primary, "worktree", "add", "--quiet", "-b", name, dir)
		write(t, dir, "only-"+name+".txt", name+"\n")
		worktrees[name] = dir
	}
	write(t, primary, "only-main.txt", "main\n")

	for name, dir := range worktrees {
		t.Run(name, func(t *testing.T) {
			command := "ls; git status --short; git branch --show-current; git worktree list --porcelain | head -1; cat " + dir + "/only-" + name + ".txt"
			want := s.here(t, dir, command)
			exit, stdout, stderr := s.run(t, dir, command)
			if exit != 0 || stdout != want {
				t.Errorf("exited %d with stdout\n%s\nwant 0 and\n%s\nstderr %q", exit, stdout, want, stderr)
			}
		})
	}

	t.Run("the main Checkout sees only its own files", func(t *testing.T) {
		command := "ls; git status --short; git branch --show-current"
		want := s.here(t, primary, command)
		exit, stdout, stderr := s.run(t, primary, command)
		if exit != 0 || stdout != want {
			t.Errorf("exited %d with stdout\n%s\nwant 0 and\n%s\nstderr %q", exit, stdout, want, stderr)
		}
	})
}
