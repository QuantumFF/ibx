package helper

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/remote"
)

const reconnectEvery = time.Second

type Helper struct {
	Machine remote.Machine
	Path    string
	State   string
}

type HelperError struct {
	Machine string
	Message string
}

func (e *HelperError) Error() string {
	return fmt.Sprintf("the helper on the Machine %s: %s", e.Machine, e.Message)
}

type LostError struct {
	Machine string
	Run     string
	Silent  time.Duration
	Err     error
}

func (e *LostError) Error() string {
	return fmt.Sprintf("lost contact with the Machine %s %s ago, and its Run %s may still be going there; `ibx stop %[3]s` stops it: %v",
		e.Machine, e.Silent.Round(time.Second), e.Run, e.Err)
}

func (e *LostError) Unwrap() error {
	return e.Err
}

type session struct {
	result      []byte
	offset      int64
	started     bool
	lastContact time.Time
}

func (h Helper) Start(req Request, stdout, stderr io.Writer) (Result, error) {
	req.Op = OpStart
	req.Machine = h.Machine.Name
	return h.follow(req, stdout, stderr)
}

func (h Helper) Env(text *string, programs []string) (RunEnv, error) {
	s, err := h.session(Request{Op: OpEnv, State: h.State, RunEnv: text, Programs: programs}, false, io.Discard, io.Discard)
	if err != nil {
		return RunEnv{}, err
	}
	var env RunEnv
	return env, json.Unmarshal(s.result, &env)
}

func (h Helper) Rejoin(run string, stdout, stderr io.Writer) (Result, bool, error) {
	result, err := h.follow(Request{Op: OpAttach, Run: run}, stdout, stderr)
	if err != nil || result.Ending == Gone {
		return Result{}, false, err
	}
	return result, true, nil
}

func (h Helper) follow(req Request, stdout, stderr io.Writer) (Result, error) {
	req.State = h.State
	started := false
	lastContact := time.Now()
	for {
		s, err := h.session(req, true, stdout, stderr)
		started = started || s.started
		if s.lastContact.After(lastContact) {
			lastContact = s.lastContact
		}
		if err == nil {
			var result Result
			if err := json.Unmarshal(s.result, &result); err != nil {
				return Result{}, err
			}
			if result.Ending == Gone && started {
				return Result{}, fmt.Errorf("the Run %s is gone from the Machine %s before ibx read its result", req.Run, h.Machine.Name)
			}
			return result, nil
		}
		var helperErr *HelperError
		if errors.As(err, &helperErr) || !started {
			return Result{}, err
		}
		if silent := time.Since(lastContact); silent > LostAfter {
			return Result{}, &LostError{Machine: h.Machine.Name, Run: req.Run, Silent: silent, Err: err}
		}
		time.Sleep(reconnectEvery)
		req.Op = OpAttach
		req.Offset = s.offset
	}
}

func (h Helper) Stop(run string, interrupt bool) (bool, error) {
	s, err := h.session(Request{Op: OpStop, State: h.State, Run: run, Interrupt: interrupt}, false, io.Discard, io.Discard)
	if err != nil {
		return false, err
	}
	var result StopResult
	return result.Found, json.Unmarshal(s.result, &result)
}

func (h Helper) Read(run string, offset, tail int64, stdout, stderr io.Writer) (Output, error) {
	s, err := h.session(Request{Op: OpRead, State: h.State, Run: run, Offset: offset, Tail: tail}, false, stdout, stderr)
	if err != nil {
		return Output{}, err
	}
	var o Output
	return o, json.Unmarshal(s.result, &o)
}

func (h Helper) Discard(run, mirror string) (bool, error) {
	s, err := h.session(Request{Op: OpDiscard, State: h.State, Run: run, Mirror: mirror}, false, io.Discard, io.Discard)
	if err != nil {
		return false, err
	}
	var result DiscardResult
	return result.Deleted, json.Unmarshal(s.result, &result)
}

func (h Helper) Runs() ([]RunInfo, error) {
	s, err := h.session(Request{Op: OpList, State: h.State}, false, io.Discard, io.Discard)
	if err != nil {
		return nil, err
	}
	var runs []RunInfo
	return runs, json.Unmarshal(s.result, &runs)
}

func (h Helper) Report(setups ...string) (Report, error) {
	s, err := h.session(Request{Op: OpReport, State: h.State, Setups: setups}, false, io.Discard, io.Discard)
	if err != nil {
		return Report{}, err
	}
	var r Report
	return r, json.Unmarshal(s.result, &r)
}

func (h Helper) Reserve(run string, seen int, short bool) (Reservation, error) {
	s, err := h.session(Request{Op: OpReserve, State: h.State, Run: run, Seen: seen, Short: short}, false, io.Discard, io.Discard)
	if err != nil {
		return Reservation{}, err
	}
	var r Reservation
	return r, json.Unmarshal(s.result, &r)
}

func (h Helper) Wait(w Waiting) (Report, error) {
	s, err := h.session(Request{Op: OpWait, State: h.State, Run: w.Run, Command: w.Command, Checkout: w.Checkout, From: w.From}, false, io.Discard, io.Discard)
	if err != nil {
		return Report{}, err
	}
	var r Report
	return r, json.Unmarshal(s.result, &r)
}

func (h Helper) Leave(run string) error {
	_, err := h.session(Request{Op: OpLeave, State: h.State, Run: run}, false, io.Discard, io.Discard)
	return err
}

func (h Helper) Move(run string, position int) (Report, error) {
	s, err := h.session(Request{Op: OpMove, State: h.State, Run: run, Position: position}, false, io.Discard, io.Discard)
	if err != nil {
		return Report{}, err
	}
	var r Report
	return r, json.Unmarshal(s.result, &r)
}

func (h Helper) Release(run string) error {
	_, err := h.session(Request{Op: OpRelease, State: h.State, Run: run}, false, io.Discard, io.Discard)
	return err
}

func (h Helper) RetrySetups(keys ...string) (RetryResult, error) {
	s, err := h.session(Request{Op: OpRetry, State: h.State, Setups: keys}, false, io.Discard, io.Discard)
	if err != nil {
		return RetryResult{}, err
	}
	var r RetryResult
	return r, json.Unmarshal(s.result, &r)
}

func (h Helper) Settings(changes ...SettingChange) (Settings, error) {
	s, err := h.session(Request{Op: OpSettings, State: h.State, Settings: changes}, false, io.Discard, io.Discard)
	if err != nil {
		return Settings{}, err
	}
	var settings Settings
	return settings, json.Unmarshal(s.result, &settings)
}

func (h Helper) session(req Request, watched bool, stdout, stderr io.Writer) (session, error) {
	s := session{offset: req.Offset}
	req.Sender = h.Machine.Here
	cmd := h.Machine.Command("exec " + remote.Quote(h.Path) + " helper")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return s, err
	}
	frames, err := cmd.StdoutPipe()
	if err != nil {
		return s, err
	}
	var sshErr bytes.Buffer
	cmd.Stderr = &sshErr
	if err := cmd.Start(); err != nil {
		return s, err
	}
	request, err := json.Marshal(req)
	if err != nil {
		return s, err
	}
	_, writeErr := stdin.Write(append(request, '\n'))
	ended := make(chan struct{})
	contact := func() {}
	if watched {
		quiet := min(silentFor, LostAfter)
		silence := time.AfterFunc(quiet, func() {
			_ = cmd.Process.Kill()
			h.Machine.Disconnect()
		})
		defer silence.Stop()
		contact = func() { silence.Reset(quiet) }
		go sendHeartbeats(stdin, ended)
	} else {
		_ = stdin.Close()
	}
	readErr := s.relay(bufio.NewReader(frames), contact, stdout, stderr)
	close(ended)
	_ = stdin.Close()
	waitErr := cmd.Wait()
	var helperErr *HelperError
	switch {
	case readErr == nil:
		return s, nil
	case errors.As(readErr, &helperErr):
		helperErr.Machine = h.Machine.Name
		return s, readErr
	case waitErr != nil:
		return s, h.Machine.Failure(waitErr, sshErr.String())
	case writeErr != nil:
		return s, fmt.Errorf("sending the request to the Machine %s: %w", h.Machine.Name, writeErr)
	}
	return s, fmt.Errorf("the Machine %s: %w %s", h.Machine.Name, readErr, strings.TrimSpace(sshErr.String()))
}

func sendHeartbeats(stdin io.Writer, ended <-chan struct{}) {
	tick := time.NewTicker(heartbeatEvery)
	defer tick.Stop()
	for {
		select {
		case <-ended:
			return
		case <-tick.C:
			if _, err := stdin.Write([]byte{'\n'}); err != nil {
				return
			}
		}
	}
}

func (s *session) relay(r io.Reader, contact func(), stdout, stderr io.Writer) error {
	for {
		kind, payload, err := readFrame(r)
		if errors.Is(err, io.EOF) {
			return errors.New("the helper stopped before the Run ended")
		}
		if err != nil {
			return err
		}
		s.lastContact = time.Now()
		contact()
		if kind != frameHeartbeat && kind != frameError {
			s.offset += frameHeader + int64(len(payload))
		}
		switch kind {
		case frameHeartbeat:
		case frameStarted:
			s.started = true
		case frameStdout:
			_, err = stdout.Write(payload)
		case frameStderr:
			_, err = stderr.Write(payload)
		case frameError:
			return &HelperError{Message: string(payload)}
		case frameResult:
			s.result = payload
			return nil
		default:
			return fmt.Errorf("the helper sent an unknown frame %q", kind)
		}
		if err != nil {
			return err
		}
	}
}
