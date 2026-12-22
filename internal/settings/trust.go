package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/known"
	"github.com/QuantumFF/ibx/internal/project"
)

type Trust int

const (
	NoProjectFile Trust = iota
	SavedThroughIBX
	Approved
	WaitingForApproval
)

func (t Trust) String() string {
	switch t {
	case SavedThroughIBX:
		return "saved"
	case Approved:
		return "approved"
	case WaitingForApproval:
		return "waiting"
	}
	return "none"
}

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
		r, err := readRecord(stateDir, c)
		if err != nil {
			return nil, err
		}
		title := project.Name(c.ProjectID) + " has Project settings ibx hasn't seen"
		if len(r.Saved)+len(r.Approved) > 0 {
			title = project.Name(c.ProjectID) + "'s Project settings changed outside ibx"
		}
		sum := digest(content)
		return []approval.Request{{
			ID:      "settings-" + digest([]byte(c.ProjectID + "\x00" + sum))[:12],
			Summary: fmt.Sprintf("%s: Project settings that ibx didn't save on this Sender", ProjectFile(c)),
			Title:   title,
			File:    ProjectFile(c),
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
		projects, err := known.Projects(stateDir)
		if err != nil {
			return nil, err
		}
		var all []approval.Request
		for _, p := range projects {
			for _, c := range p.Checkouts {
				waiting, err := WaitingApprovals(c, stateDir)()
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
