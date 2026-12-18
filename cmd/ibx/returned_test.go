package main_test

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

type returnedSetup struct {
	ibx      string
	machine  *harness.Machine
	sender   *harness.Sender
	checkout string
}

func newReturnedSetup(t *testing.T, files map[string]string) returnedSetup {
	t.Helper()
	ibx := harness.BuildIBX(t, "")
	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)
	sender.AddMachine(t, ibx, m)
	return returnedSetup{ibx: ibx, machine: m, sender: sender, checkout: sender.NewCheckout(t, files)}
}

func (s returnedSetup) run(t *testing.T, command string) (int, string, string) {
	t.Helper()
	cmd := s.sender.Command(s.ibx, "run", command)
	cmd.Dir = s.checkout
	return run(t, cmd)
}

func (s returnedSetup) mustRun(t *testing.T, command string) string {
	t.Helper()
	exit, stdout, stderr := s.run(t, command)
	if exit != 0 {
		t.Fatalf("ibx run %q exited %d\nstdout %q\nstderr %q", command, exit, stdout, stderr)
	}
	return stderr
}

func content(t *testing.T, dir, name string) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data), true
}

func wantContent(t *testing.T, dir, name, want string) {
	t.Helper()
	got, ok := content(t, dir, name)
	if !ok {
		t.Errorf("%s is missing from the Checkout, want %q", name, want)
	} else if got != want {
		t.Errorf("%s holds %q, want %q", name, got, want)
	}
}

func wantMissing(t *testing.T, dir, name string) {
	t.Helper()
	if got, ok := content(t, dir, name); ok {
		t.Errorf("%s is in the Checkout with %q, want it gone", name, got)
	}
}

func TestFilesARunChangesComeBack(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{
		"formatted.txt": "messy\n",
		"obsolete.txt":  "old\n",
	})
	write(t, s.checkout, "untracked.txt", "untracked\n")

	s.mustRun(t, "echo tidy > formatted.txt; rm obsolete.txt; mkdir -p snapshots; echo new > snapshots/new.snap; echo more >> untracked.txt")

	wantContent(t, s.checkout, "formatted.txt", "tidy\n")
	wantMissing(t, s.checkout, "obsolete.txt")
	wantContent(t, s.checkout, "snapshots/new.snap", "new\n")
	wantContent(t, s.checkout, "untracked.txt", "untracked\nmore\n")
}

func TestAFileARunReplacesWithAFolderComesBackAsTheFolder(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{
		"config":        "flat\n",
		"docs/readme":   "old\n",
		"docs/notes":    "old\n",
		"untouched.txt": "same\n",
	})

	s.mustRun(t, "rm config && mkdir config && echo split > config/main; rm -r docs && echo single > docs")

	wantContent(t, s.checkout, "config/main", "split\n")
	wantContent(t, s.checkout, "docs", "single\n")
	wantContent(t, s.checkout, "untouched.txt", "same\n")
}

func (s returnedSetup) runWhileAgentEdits(t *testing.T, command string, edit func()) (int, string, string) {
	t.Helper()
	gate := "ibx-test-gate-" + filepath.Base(s.checkout)
	script := "rm -f ~/" + gate + "; " + command + "; echo ready; until [ -e ~/" + gate + " ]; do sleep 0.05; done"
	cmd := s.sender.Command(s.ibx, "run", script)
	cmd.Dir = s.checkout
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(stdout)
	line, err := reader.ReadString('\n')
	if err != nil || line != "ready\n" {
		_ = cmd.Process.Kill()
		t.Fatalf("the Run printed %q before it was ready: %v\nstderr %q", line, err, stderr.String())
	}
	edit()
	s.machine.Exec(t, "touch ~/"+gate)
	rest, _ := io.ReadAll(reader)
	exit := 0
	var exitErr *exec.ExitError
	if err := cmd.Wait(); errors.As(err, &exitErr) {
		exit = exitErr.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return exit, string(rest), stderr.String()
}

func TestAnAgentsEditStaysWhenTheRunChangedTheSameFile(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{
		"shared.txt":  "original\n",
		"removed.txt": "original\n",
		"other.txt":   "original\n",
	})

	exit, _, stderr := s.runWhileAgentEdits(t, "echo run > shared.txt; rm removed.txt; echo run > other.txt", func() {
		write(t, s.checkout, "shared.txt", "agent\n")
		write(t, s.checkout, "removed.txt", "agent\n")
	})
	if exit != 0 {
		t.Fatalf("exited %d\nstderr %q", exit, stderr)
	}

	shared := filepath.Join(s.checkout, "shared.txt")
	runCopy := shared + ".ibx-conflict"
	wantContent(t, s.checkout, "shared.txt", "agent\n")
	wantContent(t, s.checkout, "shared.txt.ibx-conflict", "run\n")
	if !hasIBXPrefix(stderr) || !strings.Contains(stderr, shared) || !strings.Contains(stderr, runCopy) {
		t.Errorf("stderr %q, want an ibx message naming %s and %s", stderr, shared, runCopy)
	}
	wantContent(t, s.checkout, "removed.txt", "agent\n")
	wantContent(t, s.checkout, "other.txt", "run\n")

	t.Run("and the copy never reaches the Machine", func(t *testing.T) {
		exit, stdout, stderr := s.run(t, "ls -A; cat shared.txt removed.txt")
		want := ".git\nother.txt\nremoved.txt\nshared.txt\nagent\nagent\n"
		if exit != 0 || stdout != want {
			t.Errorf("exited %d with stdout %q, want 0 and %q\nstderr %q", exit, stdout, want, stderr)
		}
		wantContent(t, s.checkout, "shared.txt", "agent\n")
		wantContent(t, s.checkout, "removed.txt", "agent\n")
	})
}

func TestIgnoredFoldersComeBackOnlyWhenTheProjectNamesThem(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{
		".gitignore": "test-results/\ncache/\n",
		"ibx.toml":   "returned = [\"test-results\"]\n",
	})

	s.mustRun(t, "mkdir -p test-results/trace cache; echo first > test-results/trace/report.txt; echo scratch > cache/data")
	wantContent(t, s.checkout, "test-results/trace/report.txt", "first\n")
	wantMissing(t, s.checkout, "cache/data")

	stderr := s.mustRun(t, "echo second > test-results/trace/report.txt")
	wantContent(t, s.checkout, "test-results/trace/report.txt", "second\n")
	wantMissing(t, s.checkout, "test-results/trace/report.txt.ibx-conflict")
	if stderr != "" {
		t.Errorf("stderr %q, want nothing", stderr)
	}
}

func TestCommitsMadeInAMirrorDontComeBack(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{"a.txt": "a\n"})
	head := s.sender.Git(t, s.checkout, "rev-parse", "HEAD")

	s.mustRun(t, "mkdir -p .git/refs/heads; echo 0000000000000000000000000000000000000000 > .git/refs/heads/main; echo run > .git/ibx-test-marker")

	wantMissing(t, s.checkout, ".git/ibx-test-marker")
	if got := s.sender.Git(t, s.checkout, "rev-parse", "HEAD"); got != head {
		t.Errorf("HEAD is %s after the Run, want %s", got, head)
	}
}

func TestTwoRunsFromOneCheckoutShareItsMirror(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{"formatted.txt": "messy\n"})

	var second string
	exit, _, stderr := s.runWhileAgentEdits(t, "echo tidy > formatted.txt", func() {
		_, second, _ = s.run(t, "cat formatted.txt")
	})
	if exit != 0 {
		t.Fatalf("exited %d\nstderr %q", exit, stderr)
	}
	if second != "tidy\n" {
		t.Errorf("the second Run read %q, want the first Run's %q", second, "tidy\n")
	}
	wantContent(t, s.checkout, "formatted.txt", "tidy\n")
	wantMissing(t, s.checkout, "formatted.txt.ibx-conflict")
}

func TestAFolderTheSenderStillFillsKeepsTheRunsFileBesideIt(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{
		".gitignore":  "*.cache\n",
		"docs/readme": "old\n",
		"other.txt":   "original\n",
	})
	write(t, s.checkout, "docs/index.cache", "built\n")

	stderr := s.mustRun(t, "rm -r docs && echo single > docs; echo run > other.txt")

	docs := filepath.Join(s.checkout, "docs")
	wantContent(t, s.checkout, "docs/index.cache", "built\n")
	wantContent(t, s.checkout, "docs.ibx-conflict", "single\n")
	wantContent(t, s.checkout, "other.txt", "run\n")
	if !hasIBXPrefix(stderr) || !strings.Contains(stderr, docs+".ibx-conflict") {
		t.Errorf("stderr %q, want an ibx message naming %s.ibx-conflict", stderr, docs)
	}
	if got := s.mustRun(t, "echo run again > other.txt"); strings.Contains(got, "ibx-conflict") {
		t.Errorf("the next Run reported the conflict again: %q", got)
	}
	wantContent(t, s.checkout, "other.txt", "run again\n")
}

func TestAFileAnAgentChangedKeepsTheFolderTheRunMadeBesideIt(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{
		"config":    "flat\n",
		"other.txt": "original\n",
	})

	exit, _, stderr := s.runWhileAgentEdits(t, "rm config && mkdir config && echo split > config/main && echo extra > config/extra; echo run > other.txt", func() {
		write(t, s.checkout, "config", "agent\n")
	})
	if exit != 0 {
		t.Fatalf("exited %d\nstderr %q", exit, stderr)
	}

	config := filepath.Join(s.checkout, "config")
	wantContent(t, s.checkout, "config", "agent\n")
	wantContent(t, s.checkout, "config.ibx-conflict/main", "split\n")
	wantContent(t, s.checkout, "config.ibx-conflict/extra", "extra\n")
	wantContent(t, s.checkout, "other.txt", "run\n")
	if strings.Count(stderr, config+".ibx-conflict") != 1 {
		t.Errorf("stderr %q, want one ibx message naming %s.ibx-conflict", stderr, config)
	}

	exit, stdout, stderr := s.run(t, "ls -A; cat config")
	if want := ".git\nconfig\nother.txt\nagent\n"; exit != 0 || stdout != want {
		t.Errorf("the next Run exited %d with stdout %q, want 0 and %q\nstderr %q", exit, stdout, want, stderr)
	}
}

func (s returnedSetup) addToSyncRecord(t *testing.T, name, content string) {
	t.Helper()
	records, err := filepath.Glob(filepath.Join(s.sender.Home, ".local", "state", "*", "sync", "*.json"))
	if err != nil || len(records) != 1 {
		t.Fatalf("found sync records %q (%v), want one", records, err)
	}
	data, err := os.ReadFile(records[0])
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(content))
	record["files"].(map[string]any)[name] = map[string]any{"version": "f:" + hex.EncodeToString(sum[:]), "mirror": map[string]any{"path": name, "kind": "f"}}
	if data, err = json.Marshal(record); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(records[0], data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAConflictCopyTheSyncRecordNamesStaysOnTheSender(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{"other.txt": "original\n"})
	s.mustRun(t, "echo run > other.txt")
	if err := os.Mkdir(filepath.Join(s.checkout, "config.ibx-conflict"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"config.ibx-conflict/main", "shared.txt.ibx-conflict"} {
		write(t, s.checkout, name, "run\n")
		s.addToSyncRecord(t, name, "run\n")
	}

	s.mustRun(t, "echo again > other.txt")

	wantContent(t, s.checkout, "config.ibx-conflict/main", "run\n")
	wantContent(t, s.checkout, "shared.txt.ibx-conflict", "run\n")
	wantContent(t, s.checkout, "other.txt", "again\n")
}

func TestAConflictCopyTakesTheNextNumberWhenItsNameHoldsTheOtherKind(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{
		"config":     "flat\n",
		"shared.txt": "original\n",
	})
	write(t, s.checkout, "config.ibx-conflict", "older\n")
	if err := os.Mkdir(filepath.Join(s.checkout, "shared.txt.ibx-conflict"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, s.checkout, "shared.txt.ibx-conflict/older", "older\n")

	exit, _, stderr := s.runWhileAgentEdits(t, "rm config && mkdir config && echo split > config/main; echo run > shared.txt", func() {
		write(t, s.checkout, "config", "agent\n")
		write(t, s.checkout, "shared.txt", "agent\n")
	})
	if exit != 0 {
		t.Fatalf("exited %d\nstderr %q", exit, stderr)
	}

	wantContent(t, s.checkout, "config", "agent\n")
	wantContent(t, s.checkout, "config.ibx-conflict", "older\n")
	wantContent(t, s.checkout, "config.ibx-conflict.2/main", "split\n")
	wantContent(t, s.checkout, "shared.txt", "agent\n")
	wantContent(t, s.checkout, "shared.txt.ibx-conflict/older", "older\n")
	wantContent(t, s.checkout, "shared.txt.ibx-conflict.2", "run\n")
	for _, name := range []string{"config.ibx-conflict.2", "shared.txt.ibx-conflict.2"} {
		if !strings.Contains(stderr, filepath.Join(s.checkout, name)) {
			t.Errorf("stderr %q, want an ibx message naming %s", stderr, name)
		}
	}

	exit, stdout, stderr := s.run(t, "ls -A")
	if want := ".git\nconfig\nshared.txt\n"; exit != 0 || stdout != want {
		t.Errorf("the next Run exited %d with stdout %q, want 0 and %q\nstderr %q", exit, stdout, want, stderr)
	}
}

func TestALinkOnTheSenderNeverLetsTheRunsFilesOutOfTheCheckout(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{
		".gitignore": "out\n",
		"ibx.toml":   "returned = [\"out\"]\n",
		"logs/a":     "log\n",
	})
	outside := t.TempDir()
	write(t, outside, "a", "log\n")
	if err := os.Symlink(outside, filepath.Join(s.checkout, "out")); err != nil {
		t.Fatal(err)
	}

	exit, _, stderr := s.runWhileAgentEdits(t, "rm logs/a; mkdir out && echo run > out/report", func() {
		if err := os.RemoveAll(filepath.Join(s.checkout, "logs")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(s.checkout, "logs")); err != nil {
			t.Fatal(err)
		}
	})
	if exit != 0 {
		t.Fatalf("exited %d\nstderr %q", exit, stderr)
	}

	wantMissing(t, outside, "report")
	wantContent(t, outside, "a", "log\n")
	wantContent(t, s.checkout, "out.ibx-conflict/report", "run\n")
	if !strings.Contains(stderr, filepath.Join(s.checkout, "out.ibx-conflict")) {
		t.Errorf("stderr %q, want an ibx message naming out.ibx-conflict", stderr)
	}
}

func TestALinkTheRunLeftInAConflictCopyNeverLetsLaterFilesOutOfTheCheckout(t *testing.T) {
	t.Parallel()

	s := newReturnedSetup(t, map[string]string{"x": "flat\n"})
	outside := t.TempDir()
	editX := func(content string) func() {
		return func() { write(t, s.checkout, "x", content) }
	}

	exit, _, stderr := s.runWhileAgentEdits(t, "rm x && mkdir x && ln -s "+outside+" x/a", editX("agent\n"))
	if exit != 0 {
		t.Fatalf("the first Run exited %d\nstderr %q", exit, stderr)
	}
	if target, err := os.Readlink(filepath.Join(s.checkout, "x.ibx-conflict", "a")); err != nil || target != outside {
		t.Fatalf("x.ibx-conflict/a links to %q (%v), want the first Run's link to %s", target, err, outside)
	}

	exit, _, stderr = s.runWhileAgentEdits(t, "rm x && mkdir -p x/a && echo run > x/a/f", editX("agent again\n"))
	if exit != 0 {
		t.Fatalf("the second Run exited %d\nstderr %q", exit, stderr)
	}

	wantMissing(t, outside, "f")
	wantContent(t, s.checkout, "x", "agent again\n")
	wantContent(t, s.checkout, "x.ibx-conflict.2/a/f", "run\n")
	if !strings.Contains(stderr, filepath.Join(s.checkout, "x.ibx-conflict.2")) {
		t.Errorf("stderr %q, want an ibx message naming x.ibx-conflict.2", stderr)
	}
}
