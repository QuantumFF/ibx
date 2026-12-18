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
