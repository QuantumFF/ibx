package helper

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/QuantumFF/ibx/internal/remote"
)

func Start(m remote.Machine, helperPath string, req Request, stdout, stderr io.Writer) (Result, error) {
	cmd := m.Command("exec " + remote.Quote(helperPath) + " helper")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return Result{}, err
	}
	frames, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, err
	}
	var sshErr bytes.Buffer
	cmd.Stderr = &sshErr
	if err := cmd.Start(); err != nil {
		return Result{}, err
	}
	request, err := json.Marshal(req)
	if err != nil {
		return Result{}, err
	}
	_, writeErr := stdin.Write(append(request, '\n'))
	result, readErr := relay(bufio.NewReader(frames), stdout, stderr)
	_ = stdin.Close()
	waitErr := cmd.Wait()
	switch {
	case readErr == nil:
		return result, nil
	case waitErr != nil:
		return Result{}, m.Failure(waitErr, sshErr.String())
	case writeErr != nil:
		return Result{}, fmt.Errorf("sending the Run to the Machine %s: %w", m.Name, writeErr)
	}
	return Result{}, fmt.Errorf("the Machine %s: %w %s", m.Name, readErr, strings.TrimSpace(sshErr.String()))
}

func relay(r io.Reader, stdout, stderr io.Writer) (Result, error) {
	for {
		kind, payload, err := readFrame(r)
		if errors.Is(err, io.EOF) {
			return Result{}, errors.New("the helper stopped before the Run ended")
		}
		if err != nil {
			return Result{}, err
		}
		switch kind {
		case frameStdout:
			_, err = stdout.Write(payload)
		case frameStderr:
			_, err = stderr.Write(payload)
		case frameError:
			return Result{}, errors.New(string(payload))
		case frameResult:
			var result Result
			return result, json.Unmarshal(payload, &result)
		default:
			return Result{}, fmt.Errorf("the helper sent an unknown frame %q", kind)
		}
		if err != nil {
			return Result{}, err
		}
	}
}

func randomID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
