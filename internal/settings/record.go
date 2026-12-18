package settings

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

	"github.com/QuantumFF/ibx/internal/project"
)

type record struct {
	On    bool     `json:"on"`
	Saved []string `json:"saved,omitempty"`
}

func recordFile(stateDir string, c project.Checkout) string {
	return filepath.Join(stateDir, "projects", c.ProjectID+".json")
}

func readRecord(stateDir string, c project.Checkout) (record, error) {
	var r record
	path := recordFile(stateDir, c)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return r, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

func writeRecord(stateDir string, c project.Checkout, r record) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(recordFile(stateDir, c), append(data, '\n'))
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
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
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func IsOn(c project.Checkout, stateDir string) (bool, error) {
	r, err := readRecord(stateDir, c)
	return r.On, err
}

func SetOn(c project.Checkout, stateDir string, on bool) error {
	r, err := readRecord(stateDir, c)
	if err != nil {
		return err
	}
	r.On = on
	return writeRecord(stateDir, c, r)
}

func ProjectFile(c project.Checkout) string {
	return filepath.Join(c.Root, ProjectFileName)
}

func SaveProjectFile(c project.Checkout, stateDir string, content []byte) error {
	var s Settings
	if err := decodeLayer(content, &s); err != nil {
		return err
	}
	r, err := readRecord(stateDir, c)
	if err != nil {
		return err
	}
	if sum := digest(content); !slices.Contains(r.Saved, sum) {
		r.Saved = append(r.Saved, sum)
	}
	if err := writeRecord(stateDir, c, r); err != nil {
		return err
	}
	return writeAtomic(ProjectFile(c), content)
}

func SavedByIBX(c project.Checkout, stateDir string) (bool, error) {
	content, err := os.ReadFile(ProjectFile(c))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	r, err := readRecord(stateDir, c)
	if err != nil {
		return false, err
	}
	return slices.Contains(r.Saved, digest(content)), nil
}
