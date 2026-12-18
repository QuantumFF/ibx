package helper

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/readings"
)

func Serve(in io.Reader, out io.Writer, stateDir string) error {
	frames := frameWriter{mu: &sync.Mutex{}, w: out}
	var req Request
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		return frames.write(frameError, []byte("the helper could not read the Run request: "+err.Error()))
	}
	store := mirrors.NewStore(stateDir, readings.ForMachine(stateDir))
	release, err := store.Hold(req.Mirror)
	if err != nil {
		return frames.write(frameError, []byte(err.Error()))
	}
	defer release()
	var forgotten []string
	var tidyErr error
	tidied := make(chan struct{})
	go func() {
		defer close(tidied)
		forgotten, tidyErr = store.Tidy(req.Mirror, req.Gone)
	}()
	code, err := execute(req, frames)
	<-tidied
	if err != nil {
		return frames.write(frameError, []byte(err.Error()))
	}
	result := Result{Run: req.Run, Part: req.Part, ExitCode: code, Forgotten: forgotten}
	if tidyErr != nil {
		result.Tidying = tidyErr.Error()
	}
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return frames.write(frameResult, data)
}

func RsyncPath(helperPath, mirror string) string {
	return helperPath + " helper hold " + base64.RawURLEncoding.EncodeToString([]byte(mirror)) + " rsync"
}

func Hold(stateDir, encodedMirror string, command []string) (int, error) {
	mirror, err := base64.RawURLEncoding.DecodeString(encodedMirror)
	if err != nil || len(command) == 0 {
		return 0, fmt.Errorf("the helper got a bad hold request: %q %q", encodedMirror, command)
	}
	release, err := mirrors.NewStore(stateDir, readings.ForMachine(stateDir)).Hold(string(mirror))
	if err != nil {
		return 0, err
	}
	defer release()
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return ExitCode(cmd.Run())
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
