package mirrors

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/readings"
)

const (
	KeepUnused      = 14 * 24 * time.Hour
	MinFreeShare    = 0.10
	recordsDir      = "mirror-records"
	SetupRecordsDir = "setup"
)

type Store struct {
	dir      string
	setups   string
	readings readings.Source
}

func NewStore(stateDir string, r readings.Source) Store {
	return Store{dir: filepath.Join(stateDir, recordsDir), setups: filepath.Join(stateDir, SetupRecordsDir), readings: r}
}

func SetupKey(mirror string) string {
	return "mirror-" + key(mirror)
}

type record struct {
	Mirror   string    `json:"mirror"`
	LastUsed time.Time `json:"last_used"`
	Uses     []string  `json:"uses,omitempty"`
}

func (s Store) Hold(mirror string, uses ...string) (release func(), err error) {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	l, _, err := acquire(s.lockPath(mirror), syscall.LOCK_SH)
	if err != nil {
		return nil, fmt.Errorf("marking the Mirror %s in use: %w", mirror, err)
	}
	if err := s.write(record{Mirror: mirror, LastUsed: s.readings.Now(), Uses: uses}); err != nil {
		l.release()
		return nil, err
	}
	return l.release, nil
}

func (s Store) Tidy(current string, gone []string) (forgotten []string, err error) {
	var problems []error
	for _, mirror := range gone {
		deleted, err := s.delete(mirror, func(record) bool { return true })
		if err != nil {
			problems = append(problems, err)
		}
		if deleted {
			forgotten = append(forgotten, mirror)
		}
	}
	records, err := s.records()
	if err != nil {
		return forgotten, errors.Join(append(problems, err)...)
	}
	unused := func(r record) bool { return s.readings.Now().Sub(r.LastUsed) >= KeepUnused }
	for _, r := range records {
		if unused(r) {
			if _, err := s.delete(r.Mirror, unused); err != nil {
				problems = append(problems, err)
			}
		}
	}
	problems = append(problems, s.makeRoom(current))
	return forgotten, errors.Join(problems...)
}

type Listed struct {
	Mirror   string    `json:"mirror"`
	LastUsed time.Time `json:"last_used"`
}

func (s Store) Storage(stateDir string) ([]Listed, readings.Disk, error) {
	records, err := s.records()
	if err != nil {
		return nil, readings.Disk{}, err
	}
	slices.SortFunc(records, func(a, b record) int { return b.LastUsed.Compare(a.LastUsed) })
	var listed []Listed
	holds := stateDir
	for _, r := range records {
		if _, err := os.Stat(r.Mirror); err != nil {
			continue
		}
		if len(listed) == 0 {
			holds = r.Mirror
		}
		listed = append(listed, Listed{Mirror: r.Mirror, LastUsed: r.LastUsed})
	}
	disk, err := s.readings.Disk(holds)
	return listed, disk, err
}

func (s Store) Delete(mirror string) (bool, error) {
	return s.delete(mirror, func(record) bool { return true })
}

func (s Store) makeRoom(current string) error {
	var problems []error
	tried := map[string]bool{}
	for {
		disk, err := s.readings.Disk(current)
		if err != nil {
			return errors.Join(append(problems, err)...)
		}
		if disk.FreeShare() >= MinFreeShare {
			return errors.Join(problems...)
		}
		records, err := s.records()
		if err != nil {
			return errors.Join(append(problems, err)...)
		}
		records = slices.DeleteFunc(records, func(r record) bool { return tried[r.Mirror] })
		if len(records) == 0 {
			return errors.Join(problems...)
		}
		oldest := slices.MinFunc(records, func(a, b record) int { return a.LastUsed.Compare(b.LastUsed) })
		tried[oldest.Mirror] = true
		if _, err := s.delete(oldest.Mirror, func(record) bool { return true }); err != nil {
			problems = append(problems, err)
		}
	}
}

func (s Store) delete(mirror string, due func(record) bool) (bool, error) {
	lockPath := s.lockPath(mirror)
	if _, err := os.Stat(s.recordPath(mirror)); errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	l, ok, err := acquire(lockPath, syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil || !ok {
		return false, err
	}
	defer l.release()
	r, err := s.read(s.recordPath(mirror))
	if errors.Is(err, fs.ErrNotExist) {
		_ = os.Remove(lockPath)
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !due(r) {
		return false, nil
	}
	others, err := s.records()
	if err != nil {
		return false, err
	}
	var keep, keptUses []string
	for _, o := range others {
		if o.Mirror != mirror {
			keep = append(keep, o.Mirror)
			keptUses = append(keptUses, o.Uses...)
		}
	}
	if err := removeTree(mirror, append(slices.Clone(keep), keptUses...)); err != nil {
		return false, fmt.Errorf("deleting the Mirror %s: %w", mirror, err)
	}
	for _, use := range r.Uses {
		if slices.ContainsFunc(keptUses, func(k string) bool { return filepath.Clean(k) == filepath.Clean(use) }) {
			continue
		}
		if err := removeTree(use, keep); err != nil {
			return false, fmt.Errorf("deleting %s, which the Mirror %s used: %w", use, mirror, err)
		}
	}
	if err := os.Remove(filepath.Join(s.setups, SetupKey(mirror)+".json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if err := os.Remove(s.recordPath(mirror)); err != nil {
		return false, err
	}
	_ = os.Remove(lockPath)
	return true, nil
}

func (s Store) records() ([]record, error) {
	paths, err := filepath.Glob(filepath.Join(s.dir, "*.json"))
	if err != nil {
		return nil, err
	}
	var records []record
	for _, p := range paths {
		r, err := s.read(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	return records, nil
}

func (s Store) read(path string) (record, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return record{}, err
	}
	var r record
	if err := json.Unmarshal(data, &r); err != nil {
		return record{}, fmt.Errorf("%s is not valid: %w", path, err)
	}
	return r, nil
}

func (s Store) write(r record) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return writeAtomically(s.recordPath(r.Mirror), data)
}

func (s Store) recordPath(mirror string) string {
	return filepath.Join(s.dir, key(mirror)+".json")
}

func (s Store) lockPath(mirror string) string {
	return filepath.Join(s.dir, key(mirror)+".lock")
}

func key(mirror string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(mirror)))
	return hex.EncodeToString(sum[:])[:16]
}

func removeTree(path string, keep []string) error {
	nested := slices.ContainsFunc(keep, func(k string) bool { return within(k, path) })
	if !nested {
		if err := os.RemoveAll(path); err == nil {
			return nil
		}
		if err := makeWritable(path); err != nil {
			return err
		}
		return os.RemoveAll(path)
	}
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		child := filepath.Join(path, e.Name())
		if slices.ContainsFunc(keep, func(k string) bool { return filepath.Clean(k) == child }) {
			continue
		}
		if err := removeTree(child, keep); err != nil {
			return err
		}
	}
	return nil
}

func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, "../")
}

func makeWritable(root string) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return os.Chmod(p, 0o700)
		}
		return nil
	})
}

func writeAtomically(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
