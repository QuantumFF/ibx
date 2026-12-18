package helper

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/availability"
	"github.com/QuantumFF/ibx/internal/readings"
)

const (
	historyFile    = "cpu-samples.json"
	samplerFile    = "sampler.lock"
	samplerLingers = 15 * time.Minute
)

func (s Settings) needsIdle() bool {
	return s.OnlyWhenIdle || s.OnlyWhenOthersAreFull == WhileInUse || s.LowPriority == WhileInUse
}

func meter(state string) availability.Meter {
	return availability.Meter{Source: readings.ForMachine(state), History: filepath.Join(state, historyFile)}
}

var AvailabilityFiles = []string{historyFile, historyFile + ".lock", samplerFile, senderFile}

func readAvailability(state string, s Settings) (availability.State, error) {
	if err := os.MkdirAll(state, 0o700); err != nil {
		return availability.State{}, err
	}
	if s.needsIdle() {
		keepSampling(state)
	}
	return measureAvailability(state, s)
}

func measureAvailability(state string, s Settings) (availability.State, error) {
	return meter(state).Read(supervisors(state), s.NotWhileRunning)
}

func supervisors(state string) []int {
	dirs, _ := filepath.Glob(filepath.Join(runsDir(state), "*", "*"))
	var found []int
	for _, dir := range dirs {
		d := runDir(dir)
		if !d.supervised() {
			continue
		}
		data, err := os.ReadFile(d.pid())
		if err != nil {
			continue
		}
		if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
			found = append(found, pid)
		}
	}
	return found
}

func keepSampling(state string) {
	path := filepath.Join(state, samplerFile)
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	free := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
	_ = lock.Close()
	if !free {
		return
	}
	self, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(self, "helper", "sample", state)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

func sample(state string) error {
	path := filepath.Join(state, samplerFile)
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil
		}
		return err
	}
	m := meter(state)
	for {
		info, err := os.Stat(path)
		if err != nil || time.Since(info.ModTime()) > samplerLingers {
			return nil
		}
		if _, err := m.Read(supervisors(state), nil); err != nil {
			return err
		}
		time.Sleep(availability.SampleEvery)
	}
}
