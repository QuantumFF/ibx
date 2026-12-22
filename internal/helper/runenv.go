package helper

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/QuantumFF/ibx/internal/remote"
)

const RunEnvFile = "run-env.sh"

type RunEnv struct {
	Text    string   `json:"text"`
	Missing []string `json:"missing,omitempty"`
}

const findPrograms = `if [ -e "$1" ]; then . "$1" >/dev/null 2>&1 </dev/null || exit 125; fi
shift
for program; do command -v -- "$program" >/dev/null 2>&1 || printf '%s\n' "$program"; done`

func runEnvPath(state string) string {
	return filepath.Join(state, RunEnvFile)
}

func runEnv(state string, text *string, programs []string) (RunEnv, error) {
	if text != nil {
		if err := saveRunEnv(state, *text); err != nil {
			return RunEnv{}, err
		}
	}
	data, err := os.ReadFile(runEnvPath(state))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return RunEnv{}, err
	}
	env := RunEnv{Text: string(data)}
	if len(programs) == 0 {
		return env, nil
	}
	out, err := exec.Command("bash", append([]string{"-c", findPrograms, "ibx-run-env", runEnvPath(state)}, programs...)...).Output()
	if err != nil {
		return env, fmt.Errorf("the Run Environment in %s failed when the helper looked for programs: %w", runEnvPath(state), err)
	}
	env.Missing = strings.Fields(string(out))
	return env, nil
}

func saveRunEnv(state, text string) error {
	path := runEnvPath(state)
	if strings.TrimSpace(text) == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(state, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(state, RunEnvFile+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.WriteString(text); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if out, err := exec.Command("bash", "-c", `. "$1" </dev/null`, "ibx-run-env", tmp.Name()).CombinedOutput(); err != nil {
		return fmt.Errorf("the Run Environment failed when the helper tried it (%w), so the Machine keeps the one it had: %s", err, strings.TrimSpace(string(out)))
	}
	return os.Rename(tmp.Name(), path)
}

func withRunEnv(state, machine, command string) (string, error) {
	path, err := filepath.Abs(runEnvPath(state))
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return command, nil
	} else if err != nil {
		return "", err
	}
	before := "ibx: the Run Environment in " + path + " on " + machine + " failed with exit code "
	after := fmt.Sprintf(", so the command didn't run; `ibx machine env %s` shows it, and `ibx machine env set %[1]s < FILE` saves a fixed one", machine)
	return ". " + remote.Quote(path) + " || { printf '%s%s%s\\n' " + remote.Quote(before) + ` "$?" ` + remote.Quote(after) + " >&2; exit 125; }; " + command, nil
}
