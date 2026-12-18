package main_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

func TestOutsideAGitRepositoryTheCommandRunsHere(t *testing.T) {
	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)

	cmd := sender.Command(ibx, "run", "echo out; echo err >&2; exit 4")
	cmd.Dir = t.TempDir()
	exit, stdout, stderr := run(t, cmd)
	if exit != 4 || stdout != "out\n" {
		t.Errorf("exited %d with stdout %q, want 4 and %q", exit, stdout, "out\n")
	}
	if !hasIBXPrefix(stderr) || !strings.HasSuffix(stderr, "err\n") {
		t.Errorf("stderr is %q, want an ibx message and then %q", stderr, "err\n")
	}
}

func TestRunOnAMachine(t *testing.T) {
	ibx := harness.BuildIBX(t, "")
	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)
	if out, err := sender.Command(ibx, "machine", "add", m.Name).CombinedOutput(); err != nil {
		t.Fatalf("ibx machine add: %v\n%s", err, out)
	}
	checkout := sender.NewCheckout(t, map[string]string{
		"tracked.txt":     "committed\n",
		"gone.txt":        "deleted before the Run\n",
		".gitignore":      "ignored.txt\n",
		"pkg/lib/lib.txt": "in a subfolder\n",
	})
	write(t, checkout, "tracked.txt", "changed, not committed\n")
	write(t, checkout, "untracked.txt", "never added\n")
	write(t, checkout, "ignored.txt", "ignored by git\n")
	remove(t, checkout, "gone.txt")

	ibxRun := func(dir, command string) (int, string, string) {
		t.Helper()
		cmd := sender.Command(ibx, "run", command)
		cmd.Dir = dir
		return run(t, cmd)
	}

	t.Run("returns its output and exit code", func(t *testing.T) {
		exit, stdout, stderr := ibxRun(checkout, "hostname; echo to-stderr >&2; echo again; exit 3")
		if exit != 3 {
			t.Errorf("exit code %d, want 3", exit)
		}
		if want := m.Name + "\nagain\n"; stdout != want {
			t.Errorf("stdout %q, want %q", stdout, want)
		}
		if stderr != "to-stderr\n" {
			t.Errorf("stderr %q, want %q", stderr, "to-stderr\n")
		}
	})

	t.Run("reports a command stopped by a signal as a shell does", func(t *testing.T) {
		if exit, _, stderr := ibxRun(checkout, "kill -TERM $$"); exit != 143 {
			t.Errorf("exit code %d, want 143\nstderr %q", exit, stderr)
		}
	})

	t.Run("passes large output through unchanged", func(t *testing.T) {
		exit, stdout, stderr := ibxRun(checkout, "head -c 3000000 /dev/zero | tr '\\0' x")
		if exit != 0 || stdout != strings.Repeat("x", 3000000) {
			t.Errorf("exited %d with %d bytes of stdout, want 0 and 3000000 x's\nstderr %q", exit, len(stdout), stderr)
		}
	})

	t.Run("sees uncommitted and untracked files but not ignored ones", func(t *testing.T) {
		exit, stdout, stderr := ibxRun(checkout, "cat tracked.txt untracked.txt; ls -A")
		want := "changed, not committed\nnever added\n.gitignore\npkg\ntracked.txt\nuntracked.txt\n"
		if exit != 0 || stdout != want {
			t.Errorf("exited %d with stdout %q, want 0 and %q\nstderr %q", exit, stdout, want, stderr)
		}
	})

	t.Run("starts in the matching subfolder", func(t *testing.T) {
		exit, stdout, stderr := ibxRun(filepath.Join(checkout, "pkg", "lib"), "cat lib.txt; pwd")
		lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
		if exit != 0 || len(lines) != 2 || lines[0] != "in a subfolder" || !strings.HasSuffix(lines[1], checkout+"/pkg/lib") {
			t.Errorf("exited %d with stdout %q, want 0, %q and a folder ending in %s/pkg/lib\nstderr %q", exit, stdout, "in a subfolder", checkout, stderr)
		}
	})
}

func TestRunFailsAsIBXWhenItCantReachTheMachine(t *testing.T) {
	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)
	checkout := sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})

	send := func() (int, string, string) {
		cmd := sender.Command(ibx, "run", "echo should not run")
		cmd.Dir = checkout
		return run(t, cmd)
	}

	exit, stdout, stderr := send()
	if exit != ibxFailure || stdout != "" || !hasIBXPrefix(stderr) {
		t.Errorf("with no Machine, exited %d with stdout %q and stderr %q, want %d, nothing and an ibx message", exit, stdout, stderr, ibxFailure)
	}

	if out, err := sender.Command(ibx, "machine", "add", "unreachable.invalid").CombinedOutput(); err != nil {
		t.Fatalf("ibx machine add: %v\n%s", err, out)
	}
	exit, stdout, stderr = send()
	if exit != ibxFailure || stdout != "" || !hasIBXPrefix(stderr) || !strings.Contains(stderr, "unreachable.invalid") {
		t.Errorf("exited %d with stdout %q and stderr %q, want %d, nothing and an ibx message naming the Machine", exit, stdout, stderr, ibxFailure)
	}
}
