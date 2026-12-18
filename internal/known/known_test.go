package known_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/QuantumFF/ibx/internal/known"
	"github.com/QuantumFF/ibx/internal/project"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func newCheckout(t *testing.T, parent, name string) project.Checkout {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init", "--quiet")
	git(t, dir, "commit", "--quiet", "--allow-empty", "-m", "first")
	c, err := project.Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTheProjectsTheSenderKnowsGroupTheirCheckouts(t *testing.T) {
	t.Parallel()
	state, parent := t.TempDir(), t.TempDir()
	app := newCheckout(t, parent, "app")
	worktree := filepath.Join(parent, "app-worktree")
	git(t, app.Root, "worktree", "add", "--quiet", "-b", "other", worktree)
	lib := newCheckout(t, parent, "lib")
	gone := newCheckout(t, parent, "gone")

	if err := known.Remember(state, app); err != nil {
		t.Fatal(err)
	}
	if err := known.Remember(state, app); err != nil {
		t.Fatal(err)
	}
	if err := known.Remember(state, gone); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(gone.Root); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{worktree, lib.Root} {
		c, err := project.Find(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := known.Remember(state, c); err != nil {
			t.Fatal(err)
		}
	}

	projects, err := known.Projects(state)
	if err != nil {
		t.Fatal(err)
	}
	roots := map[string][]string{}
	for _, p := range projects {
		for _, c := range p.Checkouts {
			if c.ProjectID != p.ID {
				t.Errorf("the Checkout %s of the Project %s has the identity %s", c.Root, p.ID, c.ProjectID)
			}
			roots[p.ID] = append(roots[p.ID], c.Root)
		}
	}
	if len(projects) != 2 || len(roots[app.ProjectID]) != 2 || roots[app.ProjectID][0] != app.Root || len(roots[lib.ProjectID]) != 1 {
		t.Errorf("known Projects %v, want %s with %s and its worktree, and %s", roots, app.ProjectID, app.Root, lib.ProjectID)
	}
}

func TestNoProjectsAreKnownAtFirst(t *testing.T) {
	t.Parallel()
	projects, err := known.Projects(t.TempDir())
	if err != nil || len(projects) != 0 {
		t.Errorf("got %v, %v; want no Projects", projects, err)
	}
}
