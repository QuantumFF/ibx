package mirrors_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/readings"
)

type machine struct {
	readings.System
	now     time.Time
	free    uint64
	mirrors []string
}

func (m *machine) Now() time.Time { return m.now }

func (m *machine) Disk(string) (readings.Disk, error) {
	free := m.free
	for _, mirror := range m.mirrors {
		if _, err := os.Stat(mirror); err != nil {
			free += 30
		}
	}
	return readings.Disk{Total: 1000, Free: free}, nil
}

func use(t *testing.T, store mirrors.Store, m *machine, mirror string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(mirror, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	release, err := store.Hold(mirror)
	if err != nil {
		t.Fatal(err)
	}
	release()
	m.mirrors = append(m.mirrors, mirror)
	m.now = m.now.Add(time.Minute)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestLowDiskDeletesOldestMirrorsUntilThereIsRoom(t *testing.T) {
	root := t.TempDir()
	m := &machine{now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), free: 40}
	store := mirrors.NewStore(filepath.Join(root, "state"), m)
	var all []string
	for _, name := range []string{"oldest", "older", "newer", "current"} {
		mirror := filepath.Join(root, "mirrors", name)
		use(t, store, m, mirror)
		all = append(all, mirror)
	}

	if _, err := store.Tidy(all[3], nil); err != nil {
		t.Fatal(err)
	}

	for i, want := range []bool{false, false, true, true} {
		if got := exists(all[i]); got != want {
			t.Errorf("%s exists: %v, want %v", all[i], got, want)
		}
	}
}

func TestDeletingAMirrorKeepsMirrorsNestedInIt(t *testing.T) {
	root := t.TempDir()
	m := &machine{now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), free: 500}
	store := mirrors.NewStore(filepath.Join(root, "state"), m)
	outer := filepath.Join(root, "mirrors", "app")
	inner := filepath.Join(outer, ".claude", "worktrees", "fix")
	use(t, store, m, outer)
	use(t, store, m, inner)

	forgotten, err := store.Tidy(inner, []string{outer})
	if err != nil {
		t.Fatal(err)
	}

	if len(forgotten) != 1 || forgotten[0] != outer {
		t.Errorf("forgotten %q, want only %q", forgotten, outer)
	}
	if exists(filepath.Join(outer, "src")) {
		t.Errorf("the deleted Mirror's files are still in %s", outer)
	}
	if !exists(filepath.Join(inner, "src")) {
		t.Errorf("the nested Mirror %s lost its files", inner)
	}
}

func TestAMirrorWithReadOnlyFoldersIsDeleted(t *testing.T) {
	root := t.TempDir()
	m := &machine{now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), free: 500}
	store := mirrors.NewStore(filepath.Join(root, "state"), m)
	mirror := filepath.Join(root, "mirrors", "app")
	use(t, store, m, mirror)
	locked := filepath.Join(mirror, "src", "cache")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "module.go"), nil, 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}

	m.now = m.now.Add(mirrors.KeepUnused)
	if _, err := store.Tidy(filepath.Join(root, "mirrors"), nil); err != nil {
		t.Fatal(err)
	}

	if exists(mirror) {
		t.Errorf("%s is still there after 14 days unused", mirror)
	}
}

func TestDeletingAMirrorKeepsAGitFolderAnotherMirrorUses(t *testing.T) {
	root := t.TempDir()
	m := &machine{now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), free: 500}
	store := mirrors.NewStore(filepath.Join(root, "state"), m)
	main := filepath.Join(root, "mirrors", "app")
	worktree := filepath.Join(root, "mirrors", "app-fix")
	git := filepath.Join(main, ".git")
	if err := os.MkdirAll(filepath.Join(git, "objects"), 0o755); err != nil {
		t.Fatal(err)
	}
	use(t, store, m, main)
	release, err := store.Hold(main, git)
	if err != nil {
		t.Fatal(err)
	}
	release()
	use(t, store, m, worktree)
	release, err = store.Hold(worktree, git)
	if err != nil {
		t.Fatal(err)
	}
	release()

	if _, err := store.Tidy(worktree, []string{main}); err != nil {
		t.Fatal(err)
	}

	if exists(filepath.Join(main, "src")) {
		t.Errorf("the deleted Mirror's files are still in %s", main)
	}
	if !exists(filepath.Join(git, "objects")) {
		t.Errorf("the git folder %s, which %s uses, was deleted with the Mirror it sits in", git, worktree)
	}

	if _, err := store.Tidy(worktree, []string{worktree}); err != nil {
		t.Fatal(err)
	}

	if exists(git) {
		t.Errorf("the git folder %s is still there after the last Mirror that used it was deleted", git)
	}
}

func TestDeletingAMirrorDeletesItsSetupRecord(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	m := &machine{now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), free: 500}
	store := mirrors.NewStore(state, m)
	gone, kept := filepath.Join(root, "mirrors", "gone"), filepath.Join(root, "mirrors", "kept")
	record := func(mirror string) string {
		return filepath.Join(state, mirrors.SetupRecordsDir, mirrors.SetupKey(mirror)+".json")
	}
	for _, mirror := range []string{gone, kept} {
		use(t, store, m, mirror)
		if err := os.MkdirAll(filepath.Dir(record(mirror)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(record(mirror), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := store.Tidy(kept, []string{gone}); err != nil {
		t.Fatal(err)
	}

	if exists(record(gone)) {
		t.Errorf("the Setup record of the deleted Mirror %s is still there", gone)
	}
	if !exists(record(kept)) {
		t.Errorf("the Setup record of %s, which wasn't deleted, is gone", kept)
	}
}

func TestStorageListsTheMirrorsThatStillExistNewestFirst(t *testing.T) {
	root := t.TempDir()
	m := &machine{now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), free: 400}
	store := mirrors.NewStore(filepath.Join(root, "state"), m)
	oldest, gone, newest := filepath.Join(root, "mirrors", "oldest"), filepath.Join(root, "mirrors", "gone"), filepath.Join(root, "mirrors", "newest")
	for _, mirror := range []string{oldest, gone, newest} {
		use(t, store, m, mirror)
	}
	m.mirrors = nil
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}

	listed, disk, err := store.Storage(root)

	if err != nil || disk != (readings.Disk{Total: 1000, Free: 400}) {
		t.Errorf("the disk is %+v, want 400 of 1000 free: %v", disk, err)
	}
	if len(listed) != 2 || listed[0].Mirror != newest || listed[1].Mirror != oldest || !listed[0].LastUsed.After(listed[1].LastUsed) {
		t.Errorf("the Mirrors are %+v, want %s and then %s", listed, newest, oldest)
	}
}
