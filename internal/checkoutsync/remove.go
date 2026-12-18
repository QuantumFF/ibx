package checkoutsync

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/QuantumFF/ibx/internal/remote"
)

type RemoveRequest struct {
	Root  string   `json:"root"`
	Paths []string `json:"paths"`
}

func ServeRemove(in io.Reader) error {
	var req RemoveRequest
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		return fmt.Errorf("the helper could not read which files to remove: %w", err)
	}
	var problems []error
	for _, p := range req.Paths {
		clean := path.Clean(p)
		if path.IsAbs(clean) || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			problems = append(problems, fmt.Errorf("%q is not a path inside the Mirror", p))
			continue
		}
		err := os.Remove(filepath.Join(req.Root, filepath.FromSlash(clean)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

func removeFromMirror(m remote.Machine, helper, mirror string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	body, err := json.Marshal(RemoveRequest{Root: mirror, Paths: paths})
	if err != nil {
		return err
	}
	if _, err := m.Run("exec "+remote.Quote(helper)+" helper remove", strings.NewReader(string(body))); err != nil {
		return fmt.Errorf("removing Withheld Files from the Mirror %s: %w", mirror, err)
	}
	return nil
}

type Removed struct {
	Mirror string
	Files  []string
}

func RemoveWithheld(state string, m remote.Machine, helper, projectID string) ([]Removed, error) {
	bases, err := filepath.Glob(filepath.Join(state, "sync", "*.json"))
	if err != nil {
		return nil, err
	}
	var removed []Removed
	var problems []error
	for _, file := range bases {
		r, err := removeWithheldIn(file, m, helper, projectID)
		if err != nil {
			problems = append(problems, err)
		}
		if len(r.Files) > 0 {
			removed = append(removed, r)
		}
	}
	return removed, errors.Join(problems...)
}

func removeWithheldIn(file string, m remote.Machine, helper, projectID string) (Removed, error) {
	b, unlock, err := lockBaseFile(file)
	if err != nil {
		return Removed{}, err
	}
	defer unlock()
	if b.Machine != m.Name || b.Project != projectID {
		return Removed{}, nil
	}
	r := Removed{Mirror: b.Mirror}
	for p, e := range b.Files {
		if e.Withheld {
			r.Files = append(r.Files, p)
		}
	}
	slices.Sort(r.Files)
	if err := removeFromMirror(m, helper, b.Mirror, r.Files); err != nil {
		return Removed{}, err
	}
	for _, p := range r.Files {
		delete(b.Files, p)
	}
	return r, b.save()
}
