package helper

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/availability"
	"github.com/QuantumFF/ibx/internal/mirrorpath"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/readings"
	"github.com/QuantumFF/ibx/internal/replace"
	"github.com/QuantumFF/ibx/internal/secrets"
)

const (
	stopGrace     = 5 * time.Second
	supervisorFD  = 3
	secretsFD     = 4
	killAttempts  = 100
	giveBackEvery = 2 * time.Second
)

func supervise(d runDir) error {
	syscall.CloseOnExec(supervisorFD)
	syscall.CloseOnExec(secretsFD)
	ready := os.NewFile(supervisorFD, "ready")
	secrets, err := readSecrets()
	if err != nil {
		return notReady(ready, err)
	}
	lock, err := os.OpenFile(d.lock(), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return notReady(ready, err)
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return notReady(ready, fmt.Errorf("another helper already supervises %s: %w", d, err))
	}
	req, err := d.readRequest()
	if err != nil {
		return notReady(ready, err)
	}
	settings, err := loadMachineSettings(req.State)
	if err != nil {
		return notReady(ready, err)
	}
	store := mirrors.NewStore(req.State, readings.ForMachine(req.State))
	paths, release, err := prepare(req, store)
	if err != nil {
		return notReady(ready, err)
	}
	defer release()
	if err := becomeSubreaper(); err != nil {
		return notReady(ready, fmt.Errorf("the helper could not adopt the Run's processes: %w", err))
	}
	output, err := os.OpenFile(d.output(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return notReady(ready, err)
	}
	frames := newFrameWriter(output)
	for _, step := range []func() error{
		func() error { return frames.write(frameStarted, nil) },
		func() error { return os.WriteFile(d.heartbeat(), nil, 0o600) },
		func() error { return os.WriteFile(d.pid(), []byte(strconv.Itoa(os.Getpid())), 0o600) },
	} {
		if err := step(); err != nil {
			return notReady(ready, err)
		}
	}
	signals := make(chan os.Signal, 2)
	signal.Ignore(syscall.SIGHUP)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	r := &supervisedRun{dir: d, req: req, paths: paths, limit: settings.UnattendedLimit, frames: frames, secrets: secrets}
	if settings.LowPriority != Never {
		a, err := measureAvailability(req.State, settings)
		if err != nil {
			return notReady(ready, err)
		}
		r.low = settings.LowPriority.Applies(a.InUse)
	}
	if err := r.start(); err != nil {
		return notReady(ready, fmt.Errorf("the helper could not start the Run: %w", err))
	}
	_ = ready.Close()
	r.tidy(store)
	r.watch(signals)
	if err := r.finish(); err != nil {
		return err
	}
	_ = output.Close()
	release()
	if err := os.WriteFile(d.done(), nil, 0o600); err != nil {
		return err
	}
	for time.Since(d.lastBeat()) <= r.limit {
		time.Sleep(time.Second)
	}
	d.remove()
	return nil
}

func prepare(req Request, store mirrors.Store) (mirrorpath.Map, func(), error) {
	if req.InPlace {
		return mirrorpath.Map{}, func() {}, nil
	}
	paths, err := mirrorPaths(req)
	if err != nil {
		return paths, nil, err
	}
	release, err := store.Hold(req.Mirror, req.Uses...)
	if err != nil {
		return paths, nil, err
	}
	for _, step := range []func() error{
		func() error { return os.MkdirAll(paths.Path(req.Dir), 0o755) },
		func() error { return linkGitDir(paths.Path(req.Checkout), req.GitDir) },
	} {
		if err := step(); err != nil {
			release()
			return paths, nil, err
		}
	}
	return paths, release, nil
}

func notReady(ready *os.File, err error) error {
	_, _ = io.WriteString(ready, err.Error())
	_ = ready.Close()
	return err
}

type supervisedRun struct {
	secrets runSecrets
	dir     runDir
	req     Request
	paths   mirrorpath.Map
	limit   time.Duration
	low     bool
	lowered bool
	program string
	frames  frameWriter
	pgid    int
	copying sync.WaitGroup
	exited  chan syscall.WaitStatus
	status  syscall.WaitStatus
	ending  Ending
	tidied  chan struct{}
	forgot  []string
	tidyErr error
	memory  uint64
}

func (r *supervisedRun) tidy(store mirrors.Store) {
	r.tidied = make(chan struct{})
	if r.req.InPlace {
		close(r.tidied)
		return
	}
	go func() {
		defer close(r.tidied)
		r.forgot, r.tidyErr = store.Tidy(r.req.Mirror, r.req.Gone)
	}()
}

func (r *supervisedRun) start() error {
	command, err := withRunEnv(r.req.State, r.req.Machine, r.paths.Command(r.req.Command))
	if err != nil {
		return err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		return err
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd := exec.Command("bash", "-c", command)
	cmd.Dir = r.paths.Path(r.req.Dir)
	cmd.Stdout = outW
	cmd.Stderr = errW
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if r.low {
		if err := lowerThisThread(); err != nil {
			return fmt.Errorf("lowering the Run's priority: %w", err)
		}
	}
	secret, err := r.giveSecrets(cmd)
	if err != nil {
		return err
	}
	startErr := cmd.Start()
	_ = outW.Close()
	_ = errW.Close()
	if secret != nil {
		_ = secret.Close()
	}
	if startErr != nil {
		return startErr
	}
	r.pgid = cmd.Process.Pid
	r.copying.Go(func() { r.relay(outR, frameStdout) })
	r.copying.Go(func() { r.relay(errR, frameStderr) })
	r.exited = make(chan syscall.WaitStatus, 1)
	go reap(cmd.Process.Pid, r.exited)
	return nil
}

func (r *supervisedRun) relay(pipe *os.File, kind frameKind) {
	out := r.paths.Output(stream{frames: r.frames, kind: kind})
	hidden := replace.NewWriter(out, append(secrets.Hiding(r.secrets.Secrets), replace.Pair{Old: r.secrets.Password, New: hiddenPassword})...)
	if _, err := io.Copy(hidden, pipe); err != nil {
		_, _ = io.Copy(io.Discard, pipe)
	}
	_ = hidden.Flush()
	_ = out.Flush()
	_ = pipe.Close()
}

func reap(main int, exited chan<- syscall.WaitStatus) {
	for {
		var status syscall.WaitStatus
		pid, err := syscall.Wait4(-1, &status, 0, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return
		}
		if pid == main {
			exited <- status
		}
	}
}

func (r *supervisedRun) watch(signals <-chan os.Signal) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	check := time.NewTicker(giveBackEvery)
	defer check.Stop()
	var kill <-chan time.Time
	stop := func(ending Ending, signal syscall.Signal) {
		if r.ending != Finished {
			return
		}
		r.ending = ending
		signalTree(r.pgid, signal)
		kill = time.After(stopGrace)
	}
	for {
		select {
		case r.status = <-r.exited:
			return
		case s := <-signals:
			if s == syscall.SIGINT {
				stop(Interrupted, syscall.SIGINT)
			} else {
				stop(Stopped, syscall.SIGTERM)
			}
		case <-tick.C:
			r.memory = max(r.memory, treeMemory(os.Getpid()))
			if time.Since(r.dir.lastBeat()) > r.limit {
				stop(Unattended, syscall.SIGTERM)
			}
		case <-check.C:
			if r.ending == Finished {
				r.giveBack(stop)
			}
		case <-kill:
			signalTree(r.pgid, syscall.SIGKILL)
		}
	}
}

func (r *supervisedRun) giveBack(stop func(Ending, syscall.Signal)) {
	settings, err := loadMachineSettings(r.req.State)
	if err != nil {
		return
	}
	running, err := availability.Running(readings.ForMachine(r.req.State), supervisors(r.req.State), settings.NotWhileRunning)
	if err != nil || len(running) == 0 {
		return
	}
	if r.req.Repeatable {
		r.program = running[0]
		stop(Moved, syscall.SIGTERM)
		return
	}
	lowerTree(r.pgid)
	if !r.lowered {
		r.lowered = true
		_ = r.frames.write(frameStderr, []byte(fmt.Sprintf("ibx: %s started on the Machine, so the Run %s continues at low CPU and I/O priority\n", running[0], r.req.Run)))
	}
}

func (r *supervisedRun) finish() error {
	if signalTree(r.pgid, syscall.SIGTERM) > 0 {
		deadline := time.Now().Add(stopGrace)
		for len(descendants(os.Getpid())) > 0 && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
		for range killAttempts {
			if signalTree(r.pgid, syscall.SIGKILL) == 0 {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	r.copying.Wait()
	<-r.tidied
	result := Result{Run: r.req.Run, Part: r.req.Part, ExitCode: exitCode(r.status), Ending: r.ending, Forgotten: r.forgot, PeakMemory: max(r.memory, largestReapedChild())}
	if r.tidyErr != nil {
		result.Tidying = r.tidyErr.Error()
	}
	if r.ending == Unattended {
		result.UnattendedLimit = r.limit
	}
	if r.ending == Moved {
		result.Program = r.program
	}
	if r.req.Setup != nil {
		if err := endSetup(r.req, r.ending, result.ExitCode); err != nil {
			if err := r.frames.write(frameStderr, []byte("ibx: the helper could not record how the Setup Script ended: "+err.Error()+"\n")); err != nil {
				return err
			}
		}
	}
	payload, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return r.frames.write(frameResult, payload)
}

func exitCode(status syscall.WaitStatus) int {
	if status.Signaled() {
		return 128 + int(status.Signal())
	}
	return status.ExitStatus()
}

const hiddenPassword = "[hidden sudo password]"

const askpass = "#!/bin/sh\nprintf '%s\\n' \"$IBX_SUDO_PASSWORD\"\n"

type runSecrets struct {
	Password string            `json:"password,omitempty"`
	Secrets  map[string]string `json:"secrets,omitempty"`
}

func readSecrets() (runSecrets, error) {
	var secrets runSecrets
	f := os.NewFile(secretsFD, "secrets")
	if f == nil {
		return secrets, nil
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(f)
	if errors.Is(err, syscall.EBADF) || err == nil && len(data) == 0 {
		return secrets, nil
	}
	if err != nil {
		return secrets, err
	}
	return secrets, json.Unmarshal(data, &secrets)
}

func (r *supervisedRun) giveSecrets(cmd *exec.Cmd) (*os.File, error) {
	if len(r.secrets.Secrets) > 0 {
		cmd.Env = os.Environ()
		for _, name := range slices.Sorted(maps.Keys(r.secrets.Secrets)) {
			cmd.Env = append(cmd.Env, name+"="+r.secrets.Secrets[name])
		}
	}
	if r.secrets.Password == "" {
		return nil, nil
	}
	path, err := filepath.Abs(r.dir.file("askpass"))
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(askpass), 0o700); err != nil {
		return nil, err
	}
	secret, secretW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	go func() {
		_, _ = io.WriteString(secretW, r.secrets.Password+"\n")
		_ = secretW.Close()
	}()
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Env = append(cmd.Env, "SUDO_ASKPASS="+path)
	cmd.ExtraFiles = []*os.File{secret}
	return secret, nil
}
