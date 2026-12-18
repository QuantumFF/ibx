package known

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/QuantumFF/ibx/internal/project"
)

const fileName = "checkouts.json"

type Project struct {
	ID        string
	Checkouts []project.Checkout
}

func Remember(stateDir string, c project.Checkout) error {
	path := filepath.Join(stateDir, fileName)
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("locking %s: %w", path, err)
	}
	roots, err := remembered(path)
	if err != nil || slices.Contains(roots, c.Root) {
		return err
	}
	data, err := json.MarshalIndent(append(roots, c.Root), "", "  ")
	if err != nil {
		return err
	}
	partial := path + ".partial"
	if err := os.WriteFile(partial, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(partial, path)
}

func remembered(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var roots []string
	if err := json.Unmarshal(data, &roots); err != nil {
		return nil, fmt.Errorf("%s is not valid: %w", path, err)
	}
	return roots, nil
}

func Projects(stateDir string) ([]Project, error) {
	roots, err := remembered(filepath.Join(stateDir, fileName))
	if err != nil {
		return nil, err
	}
	byProject := map[string]map[string]project.Checkout{}
	for _, root := range roots {
		c, err := project.Find(root)
		if err != nil || c.Root != root {
			continue
		}
		if byProject[c.ProjectID] == nil {
			byProject[c.ProjectID] = map[string]project.Checkout{}
		}
		byProject[c.ProjectID][c.Root] = c
	}
	var projects []Project
	for _, id := range slices.Sorted(maps.Keys(byProject)) {
		p := Project{ID: id}
		for _, root := range slices.Sorted(maps.Keys(byProject[id])) {
			p.Checkouts = append(p.Checkouts, byProject[id][root])
		}
		projects = append(projects, p)
	}
	return projects, nil
}

func Find(stateDir, projectID string) (Project, error) {
	projects, err := Projects(stateDir)
	if err != nil {
		return Project{}, err
	}
	for _, p := range projects {
		if p.ID == projectID {
			return p, nil
		}
	}
	return Project{}, fmt.Errorf("ibx doesn't know the Project %s on this Sender", projectID)
}
