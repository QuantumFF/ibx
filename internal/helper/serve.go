package helper

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/QuantumFF/ibx/internal/mirrorpath"
)

func Serve(in io.Reader, out io.Writer) error {
	frames := frameWriter{mu: &sync.Mutex{}, w: out}
	var req Request
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		return frames.write(frameError, []byte("the helper could not read the Run request: "+err.Error()))
	}
	code, err := execute(req, frames)
	if err != nil {
		return frames.write(frameError, []byte(err.Error()))
	}
	result, err := json.Marshal(Result{Run: req.Run, Part: req.Part, ExitCode: code})
	if err != nil {
		return err
	}
	return frames.write(frameResult, result)
}

func execute(req Request, frames frameWriter) (int, error) {
	paths, err := mirrorPaths(req)
	if err != nil {
		return 0, err
	}
	dir := paths.Path(req.Dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, fmt.Errorf("the helper could not make the Run's folder: %w", err)
	}
	if err := linkGitDir(paths.Path(req.Checkout), req.GitDir); err != nil {
		return 0, err
	}
	stdout := paths.Output(stream{frames: frames, kind: frameStdout})
	stderr := paths.Output(stream{frames: frames, kind: frameStderr})
	cmd := exec.Command("bash", "-c", paths.Command(req.Command))
	cmd.Dir = dir
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	code, err := ExitCode(cmd.Run())
	return code, errors.Join(err, stdout.Flush(), stderr.Flush())
}

func mirrorPaths(req Request) (mirrorpath.Map, error) {
	mirrors := req.Mirrors
	if !filepath.IsAbs(mirrors) {
		home, err := os.UserHomeDir()
		if err != nil {
			return mirrorpath.Map{}, fmt.Errorf("the helper could not find the home folder: %w", err)
		}
		mirrors = filepath.Join(home, mirrors)
	}
	if err := os.MkdirAll(mirrors, 0o755); err != nil {
		return mirrorpath.Map{}, fmt.Errorf("the helper could not make the mirror folder: %w", err)
	}
	names := []string{mirrors}
	if real, err := filepath.EvalSymlinks(mirrors); err == nil && real != mirrors {
		names = append(names, real)
	}
	return mirrorpath.Map{Mirrors: names, Roots: req.Mirrored}, nil
}

func linkGitDir(mirror, gitDir string) error {
	if gitDir == ".git" {
		return nil
	}
	if err := os.WriteFile(filepath.Join(mirror, ".git"), []byte("gitdir: "+gitDir+"\n"), 0o644); err != nil {
		return fmt.Errorf("the helper could not point the Mirror at its git folder: %w", err)
	}
	return nil
}

func ExitCode(err error) (int, error) {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return 0, err
	}
	if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal()), nil
	}
	return exit.ExitCode(), nil
}
