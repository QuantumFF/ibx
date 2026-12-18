package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/project"
)

type Trust int

const (
	NoProjectFile Trust = iota
	SavedThroughIBX
	Approved
	WaitingForApproval
)

var ErrWaitingForApproval = errors.New("waits for a person's approval before it runs anything; list what waits with: ibx approvals")

func CheckTrust(c project.Checkout, stateDir string) (Trust, error) {
	t, _, err := trust(c, stateDir)
	return t, err
}

func RequireTrusted(c project.Checkout, stateDir string) error {
	t, err := CheckTrust(c, stateDir)
	if err != nil {
		return err
	}
	if t == WaitingForApproval {
		return fmt.Errorf("%s %w", ProjectFile(c), ErrWaitingForApproval)
	}
	return nil
}

func WaitingApprovals(c project.Checkout, stateDir string) approval.Source {
	return func() ([]approval.Request, error) {
		t, content, err := trust(c, stateDir)
		if err != nil || t != WaitingForApproval {
			return nil, err
		}
		sum := digest(content)
		return []approval.Request{{
			ID:      "settings-" + digest([]byte(c.ProjectID + "\x00" + sum))[:12],
			Summary: fmt.Sprintf("%s: Project settings that ibx didn't save on this Sender", ProjectFile(c)),
			Detail:  string(content),
			Grant:   func() error { return approve(c, stateDir, sum) },
		}}, nil
	}
}

func trust(c project.Checkout, stateDir string) (Trust, []byte, error) {
	content, err := os.ReadFile(ProjectFile(c))
	if errors.Is(err, fs.ErrNotExist) {
		return NoProjectFile, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	r, err := readRecord(stateDir, c)
	if err != nil {
		return 0, nil, err
	}
	sum := digest(content)
	switch {
	case slices.Contains(r.Saved, sum):
		return SavedThroughIBX, content, nil
	case slices.Contains(r.Approved, sum):
		return Approved, content, nil
	}
	if !slices.Contains(r.Checkouts, c.Root) {
		r.Checkouts = append(r.Checkouts, c.Root)
		if err := writeRecord(stateDir, c, r); err != nil {
			return 0, nil, err
		}
	}
	return WaitingForApproval, content, nil
}

func approve(c project.Checkout, stateDir, sum string) error {
	r, err := readRecord(stateDir, c)
	if err != nil {
		return err
	}
	if !slices.Contains(r.Approved, sum) {
		r.Approved = append(r.Approved, sum)
	}
	return writeRecord(stateDir, c, r)
}

func EveryWaitingApproval(stateDir string) approval.Source {
	return func() ([]approval.Request, error) {
		records, err := filepath.Glob(filepath.Join(stateDir, "projects", "*.json"))
		if err != nil {
			return nil, err
		}
		var all []approval.Request
		for _, path := range records {
			id := strings.TrimSuffix(filepath.Base(path), ".json")
			r, err := readRecord(stateDir, project.Checkout{ProjectID: id})
			if err != nil {
				return nil, err
			}
			for _, root := range r.Checkouts {
				waiting, err := WaitingApprovals(project.Checkout{Root: root, ProjectID: id}, stateDir)()
				if err != nil {
					return nil, err
				}
				for _, w := range waiting {
					if !slices.ContainsFunc(all, func(o approval.Request) bool { return o.ID == w.ID }) {
						all = append(all, w)
					}
				}
			}
		}
		return all, nil
	}
}

func DescribeTrust(c project.Checkout, stateDir string) string {
	file := ProjectFile(c)
	t, err := CheckTrust(c, stateDir)
	switch {
	case err != nil:
		return fmt.Sprintf("%s: %v", file, err)
	case t == NoProjectFile:
		return file + " does not exist"
	case t == SavedThroughIBX:
		return file + " was saved by ibx on this Sender"
	case t == Approved:
		return file + " was approved on this Sender"
	}
	return file + " was not saved by ibx on this Sender and waits for approval; list what waits with: ibx approvals"
}
