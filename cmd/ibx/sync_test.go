package main_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunsToOneMachineShareOneSSHConnection(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	write(t, o.checkout, "a.txt", "changed\n")
	if exit, _, stderr := o.ibxRun(t, "echo b > b.txt"); exit != 0 {
		t.Fatalf("the first Run exited %d\n%s", exit, stderr)
	}
	before := o.machine.Logins(t)
	for range 3 {
		write(t, o.checkout, "a.txt", "changed again\n")
		if exit, _, stderr := o.ibxRun(t, "cat a.txt > c.txt"); exit != 0 {
			t.Fatalf("a later Run exited %d\n%s", exit, stderr)
		}
	}
	if after := o.machine.Logins(t); after != before {
		t.Errorf("three more Runs logged in to the Machine %d more times, want 0", after-before)
	}
}

func TestFilesThatVanishDuringASyncDontFailIt(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	stop := make(chan struct{})
	churned := make(chan struct{})
	go func() {
		defer close(churned)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			var paths []string
			for j := range 50 {
				for _, name := range []string{
					fmt.Sprintf("scratch-%d.tmp", j),
					fmt.Sprintf("deep/%d/scratch.tmp", j),
					fmt.Sprintf(".git/objects/%02x/tmp_obj_%d", (i+j)%256, j),
					fmt.Sprintf(".git/ibx-churn/%d", j),
				} {
					path := filepath.Join(o.checkout, name)
					_ = os.MkdirAll(filepath.Dir(path), 0o755)
					_ = os.WriteFile(path, []byte(strings.Repeat("churn\n", 1000*j)), 0o644)
					paths = append(paths, path)
				}
			}
			for _, path := range paths {
				_ = os.Remove(path)
				_ = os.Remove(filepath.Dir(path))
			}
		}
	}()
	defer func() {
		close(stop)
		<-churned
	}()
	for i := range 10 {
		if exit, _, stderr := o.ibxRun(t, "true"); exit != 0 {
			t.Fatalf("Run %d exited %d while files came and went\n%s", i, exit, stderr)
		}
	}
}

func TestDependencyFoldersNeverTravel(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	write(t, o.checkout, "ibx.toml", "returned = [\".\"]\n")
	for _, name := range []string{"node_modules/left-pad/index.js", "web/node_modules/react/index.js", ".venv/lib/site.py"} {
		path := filepath.Join(o.checkout, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Dir(path), filepath.Base(path), "from the Sender\n")
	}

	exit, stdout, stderr := o.ibxRun(t, "find . -path ./.git -prune -o -type f -print | sort; mkdir -p node_modules/made web/node_modules/made; echo run > node_modules/made/x.js; echo run > web/node_modules/made/x.js; echo run > web/kept.txt")
	if exit != 0 {
		t.Fatalf("exited %d\nstderr %q", exit, stderr)
	}
	if want := "./a.txt\n./ibx.toml\n"; stdout != want {
		t.Errorf("the Mirror held\n%s\nwant only\n%s", stdout, want)
	}
	wantMissing(t, o.checkout, "node_modules/made/x.js")
	wantMissing(t, o.checkout, "web/node_modules/made/x.js")
	wantContent(t, o.checkout, "web/kept.txt", "run\n")
}

func TestAMirrorDeletedBetweenRunsIsFilledAgain(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	if exit, _, stderr := o.ibxRun(t, "true"); exit != 0 {
		t.Fatalf("the first Run exited %d\n%s", exit, stderr)
	}
	o.machine.Exec(t, "rm -rf ~/.local/state/ibx-dev/mirrors")
	exit, stdout, stderr := o.ibxRun(t, "cat a.txt; git log --format=%s")
	if exit != 0 || stdout != "a\nstart\n" {
		t.Errorf("after the Mirror was deleted, exited %d with stdout %q, want 0 and %q\nstderr %q", exit, stdout, "a\nstart\n", stderr)
	}
}

func TestGitChangesOnTheSenderReachTheNextRun(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	o.sender.Git(t, o.checkout, "branch", "aaa")
	o.sender.Git(t, o.checkout, "branch", "bbb")
	for _, step := range []struct {
		change func()
		want   string
	}{
		{func() { o.sender.Git(t, o.checkout, "switch", "--quiet", "aaa") }, "aaa start"},
		{func() { o.sender.Git(t, o.checkout, "switch", "--quiet", "bbb") }, "bbb start"},
		{func() { o.sender.Git(t, o.checkout, "commit", "--quiet", "--allow-empty", "--message", "next") }, "bbb next"},
		{func() {}, "bbb next"},
	} {
		step.change()
		exit, stdout, stderr := o.ibxRun(t, "echo $(git branch --show-current) $(git log -1 --format=%s)")
		if exit != 0 || stdout != step.want+"\n" {
			t.Errorf("exited %d with stdout %q, want 0 and %q\nstderr %q", exit, stdout, step.want+"\n", stderr)
		}
	}
}

func TestAGitChangeInTheSameSecondAsTheLastSyncReachesTheNextRun(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	o.sender.Git(t, o.checkout, "branch", "aaa")
	o.sender.Git(t, o.checkout, "branch", "bbb")
	second := time.Now().Truncate(time.Second)
	for i, step := range []struct {
		branch string
		want   string
	}{
		{"aaa", "aaa\n"},
		{"bbb", "bbb\n"},
	} {
		o.sender.Git(t, o.checkout, "switch", "--quiet", step.branch)
		head := filepath.Join(o.checkout, ".git", "HEAD")
		if err := os.Chtimes(head, second, second.Add(time.Duration(i+1)*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		exit, stdout, stderr := o.ibxRun(t, "git branch --show-current")
		if exit != 0 || stdout != step.want {
			t.Errorf("exited %d with stdout %q, want 0 and %q\nstderr %q", exit, stdout, step.want, stderr)
		}
	}
}

func TestAFileChangeInTheSameSecondAsTheLastSyncReachesTheNextRun(t *testing.T) {
	t.Parallel()

	o := newOneMachine(t)
	second := time.Now().Truncate(time.Second)
	for i, content := range []string{"x\n", "y\n"} {
		write(t, o.checkout, "a.txt", content)
		if err := os.Chtimes(filepath.Join(o.checkout, "a.txt"), second, second.Add(time.Duration(i+1)*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		exit, stdout, stderr := o.ibxRun(t, "cat a.txt")
		if exit != 0 || stdout != content {
			t.Errorf("exited %d with stdout %q, want 0 and %q\nstderr %q", exit, stdout, content, stderr)
		}
	}
}
