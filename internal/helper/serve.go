package helper

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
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
	if err := os.MkdirAll(req.Dir, 0o755); err != nil {
		return 0, fmt.Errorf("the helper could not make the Run's folder: %w", err)
	}
	cmd := exec.Command("bash", "-c", req.Command)
	cmd.Dir = req.Dir
	cmd.Stdout = stream{frames: frames, kind: frameStdout}
	cmd.Stderr = stream{frames: frames, kind: frameStderr}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return ExitCode(cmd.Run())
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
