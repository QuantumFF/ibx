package lost

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

type Run struct {
	Run     string `json:"run"`
	Machine string `json:"machine"`
	Mirror  string `json:"mirror"`
}

var runID = regexp.MustCompile(`^[0-9a-f]{1,64}$`)

func folder(state string) string {
	return filepath.Join(state, "lost")
}

func file(state, run string) (string, error) {
	if !runID.MatchString(run) {
		return "", fmt.Errorf("%q is not a Run identifier", run)
	}
	return filepath.Join(folder(state), run+".json"), nil
}

func Remember(state string, r Run) error {
	path, err := file(state, r.Run)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder(state), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	partial := path + ".partial"
	if err := os.WriteFile(partial, data, 0o600); err != nil {
		return err
	}
	return os.Rename(partial, path)
}

func On(state, machine string) ([]Run, error) {
	paths, err := filepath.Glob(filepath.Join(folder(state), "*.json"))
	if err != nil {
		return nil, err
	}
	var runs []Run
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var r Run
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, fmt.Errorf("%s is not valid: %w", p, err)
		}
		if r.Machine == machine {
			runs = append(runs, r)
		}
	}
	return runs, nil
}

func Forget(state, run string) error {
	path, err := file(state, run)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func ForgetMachine(state, machine string) error {
	runs, err := On(state, machine)
	if err != nil {
		return err
	}
	var problems []error
	for _, r := range runs {
		problems = append(problems, Forget(state, r.Run))
	}
	return errors.Join(problems...)
}
