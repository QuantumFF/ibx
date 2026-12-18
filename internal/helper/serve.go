package helper

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/mirrorpath"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/readings"
)

const outputPoll = 25 * time.Millisecond

func Main(args []string, in io.Reader, out io.Writer) error {
	switch {
	case len(args) == 0:
		return Serve(in, out)
	case len(args) == 2 && args[0] == "supervise":
		return supervise(runDir(args[1]))
	case len(args) == 2 && args[0] == "sample":
		return sample(args[1])
	}
	return errors.New("usage: ibx helper")
}

func Serve(in io.Reader, out io.Writer) error {
	frames := newFrameWriter(out)
	input := bufio.NewReader(in)
	var req Request
	line, err := input.ReadBytes('\n')
	if err == nil {
		err = json.Unmarshal(line, &req)
	}
	if err != nil {
		return frames.write(frameError, []byte("the helper could not read the request: "+err.Error()))
	}
	if req.Sender {
		if err := markSender(req.State); err != nil {
			return frames.write(frameError, []byte("the helper could not record that this Machine is a Sender: "+err.Error()))
		}
	}
	if req.Op == OpAttach {
		if d, err := findRun(req.State, req.Run, req.Part); err == nil {
			if other := d.otherHelper(); other != "" {
				return handOver(other, line, input, out)
			}
		}
	}
	if err := serve(req, input, frames); err != nil {
		return frames.write(frameError, []byte(err.Error()))
	}
	return nil
}

func serve(req Request, input *bufio.Reader, frames frameWriter) error {
	switch req.Op {
	case OpStart:
		d, err := findRun(req.State, req.Run, req.Part)
		if err != nil {
			return err
		}
		started, done, err := startUnlessRefused(d, req)
		if err != nil {
			return err
		}
		if done != nil {
			return reply(frames, *done)
		}
		deleteUnusedHelpers(req.Helpers, req.State)
		return attach(started, 0, input, frames)
	case OpAttach:
		d, err := findRun(req.State, req.Run, req.Part)
		if err != nil {
			return err
		}
		if !d.exists() {
			return reply(frames, Result{Run: req.Run, Part: req.Part, Ending: Gone})
		}
		return attach(d, req.Offset, input, frames)
	case OpStop:
		found, err := stopRun(req.State, req.Run, req.Interrupt)
		if err != nil {
			return err
		}
		return reply(frames, StopResult{Found: found})
	case OpDiscard:
		deleted, err := discardRun(req.State, req.Run, req.Mirror)
		if err != nil {
			return err
		}
		return reply(frames, DiscardResult{Deleted: deleted})
	case OpSettings:
		settings, err := changeMachineSettings(req.State, req.Settings)
		if err != nil {
			return err
		}
		return reply(frames, settings)
	case OpReserve:
		r, err := reserveRoom(req.State, req.Run, req.Seen, req.Short)
		if err != nil {
			return err
		}
		return reply(frames, r)
	case OpRelease:
		if err := releaseRoom(req.State, req.Run); err != nil {
			return err
		}
		return reply(frames, struct{}{})
	case OpWait:
		r, err := waitInQueue(req)
		if err != nil {
			return err
		}
		return reply(frames, r)
	case OpLeave:
		if err := leaveQueue(req.State, req.Run); err != nil {
			return err
		}
		return reply(frames, struct{}{})
	case OpMove:
		r, err := moveInQueue(req.State, req.Run, req.Position)
		if err != nil {
			return err
		}
		return reply(frames, r)
	case OpReport:
		r, err := report(req.State, req.Setups)
		if err != nil {
			return err
		}
		return reply(frames, r)
	case OpRetry:
		r, err := retrySetups(req.State, req.Setups)
		if err != nil {
			return err
		}
		return reply(frames, r)
	case OpEnv:
		env, err := runEnv(req.State, req.RunEnv, req.Programs)
		if err != nil {
			return err
		}
		return reply(frames, env)
	case OpRead:
		return readOutput(req.State, req.Run, req.Part, req.Offset, req.Tail, frames)
	case OpList:
		runs, err := listRuns(req.State)
		if err != nil {
			return err
		}
		return reply(frames, runs)
	}
	return fmt.Errorf("the helper doesn't know the request %q", req.Op)
}

func reply(frames frameWriter, v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return frames.write(frameResult, payload)
}

func RsyncPath(helperPath, mirror string, uses []string) string {
	held := strings.Join(append([]string{mirror}, uses...), "\x00")
	return helperPath + " helper hold " + base64.RawURLEncoding.EncodeToString([]byte(held)) + " rsync"
}

func Hold(stateDir, encodedMirror string, command []string) (int, error) {
	held, err := base64.RawURLEncoding.DecodeString(encodedMirror)
	if err != nil || len(command) == 0 {
		return 0, fmt.Errorf("the helper got a bad hold request: %q %q", encodedMirror, command)
	}
	mirror, uses, _ := strings.Cut(string(held), "\x00")
	var used []string
	if uses != "" {
		used = strings.Split(uses, "\x00")
	}
	release, err := mirrors.NewStore(stateDir, readings.ForMachine(stateDir)).Hold(mirror, used...)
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

func startUnlessRefused(d runDir, req Request) (runDir, *Result, error) {
	if err := os.MkdirAll(req.State, 0o700); err != nil {
		return "", nil, err
	}
	unlock, err := lockFile(filepath.Join(req.State, StartLockFile))
	if err != nil {
		return "", nil, err
	}
	defer unlock()
	defer func() { _ = releaseRoom(req.State, req.Run) }()
	if err := leaveQueue(req.State, req.Run); err != nil {
		return "", nil, err
	}
	if req.Setup == nil {
		if err := refuseNewRun(req.State, req.Run); err != nil {
			return "", nil, err
		}
		return d, nil, start(d, req)
	}
	other, done, err := joinSetup(req)
	if err != nil || done != nil || other != "" {
		return other, done, err
	}
	if err := refuseNewRun(req.State, req.SetupFor); err != nil {
		return "", nil, err
	}
	if err := writeSetup(req.State, req.Setup.Key, SetupRecord{Digest: req.Setup.Digest, Status: SetupRunning, Run: req.Run}); err != nil {
		return "", nil, err
	}
	if err := start(d, req); err != nil {
		_ = removeSetup(req.State, req.Setup.Key)
		return "", nil, err
	}
	return d, nil, nil
}

func start(d runDir, req Request) error {
	if d.exists() {
		return fmt.Errorf("the Run %s already exists on this Machine", req.Run)
	}
	if err := os.MkdirAll(string(d), 0o700); err != nil {
		return fmt.Errorf("the helper could not make the Run's folder: %w", err)
	}
	secrets, err := json.Marshal(runSecrets{Password: req.Password, Secrets: req.Secrets})
	if err != nil {
		return err
	}
	req.Password, req.Secrets = "", nil
	request, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if err := os.WriteFile(d.request(), request, 0o600); err != nil {
		return err
	}
	if err := d.recordHelper(); err != nil {
		return err
	}
	settings, err := loadMachineSettings(req.State)
	if err != nil {
		return err
	}
	if settings.needsIdle() {
		keepSampling(req.State)
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	ready, readyW, err := os.Pipe()
	if err != nil {
		return err
	}
	defer func() { _ = ready.Close() }()
	secret, secretW, err := os.Pipe()
	if err != nil {
		return err
	}
	defer func() { _ = secret.Close() }()
	log, err := os.Create(d.file("supervisor.log"))
	if err != nil {
		return err
	}
	cmd := exec.Command(self, "helper", "supervise", string(d))
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.ExtraFiles = []*os.File{readyW, secret}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	startErr := cmd.Start()
	_ = readyW.Close()
	_ = secret.Close()
	if startErr == nil {
		_, _ = secretW.Write(secrets)
	}
	_ = secretW.Close()
	_ = log.Close()
	if startErr != nil {
		d.remove()
		return fmt.Errorf("the helper could not start its supervisor: %w", startErr)
	}
	_ = cmd.Process.Release()
	failure, err := io.ReadAll(ready)
	if err == nil && len(failure) > 0 {
		err = errors.New(string(failure))
	}
	if err != nil {
		d.remove()
		return err
	}
	return nil
}

func attach(d runDir, offset int64, input *bufio.Reader, frames frameWriter) error {
	detached := make(chan struct{})
	beats := make(chan struct{}, 1)
	go func() {
		defer close(detached)
		for {
			if _, err := input.ReadByte(); err != nil {
				return
			}
			select {
			case beats <- struct{}{}:
			default:
			}
		}
	}()
	output, err := os.Open(d.output())
	if err != nil {
		return fmt.Errorf("the Run's output: %w", err)
	}
	defer func() { _ = output.Close() }()
	pos := offset
	lastBeat, lastSent, lastTouch := time.Now(), time.Now(), time.Now()
	for {
		if time.Since(lastTouch) >= time.Second {
			_ = d.beat()
			lastTouch = time.Now()
		}
		finished := d.finished()
		alive := finished || d.supervised()
		next, ended, err := sendFrames(output, pos, frames)
		if err != nil || ended {
			return err
		}
		if next != pos {
			pos, lastSent = next, time.Now()
		}
		switch {
		case finished:
			return errors.New("the Run's output on this Machine ends without a result")
		case !alive:
			return errors.New("the Run on this Machine ended without a result; the Machine may have restarted")
		case time.Since(lastSent) >= heartbeatEvery:
			if err := frames.write(frameHeartbeat, nil); err != nil {
				return nil
			}
			lastSent = time.Now()
		}
		select {
		case <-detached:
			return nil
		case <-beats:
			lastBeat = time.Now()
		case <-time.After(outputPoll):
		}
		if time.Since(lastBeat) > silentFor {
			return nil
		}
	}
}

func sendFrames(output *os.File, pos int64, frames frameWriter) (int64, bool, error) {
	for {
		var header [frameHeader]byte
		if _, err := output.ReadAt(header[:], pos); err != nil {
			return pos, false, ignoreEOF(err)
		}
		size := binary.BigEndian.Uint32(header[1:])
		if size > maxFrame {
			return pos, false, fmt.Errorf("the Run's output has a frame of %d bytes at %d", size, pos)
		}
		payload := make([]byte, size)
		if _, err := output.ReadAt(payload, pos+frameHeader); err != nil {
			return pos, false, ignoreEOF(err)
		}
		kind := frameKind(header[0])
		if err := frames.write(kind, payload); err != nil {
			return pos, false, err
		}
		pos += frameHeader + int64(size)
		if kind == frameResult {
			return pos, true, nil
		}
	}
}

func ignoreEOF(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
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
