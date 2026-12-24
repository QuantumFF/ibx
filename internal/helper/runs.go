package helper

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/readings"
)

const discardWithin = 5 * time.Second

var runID = regexp.MustCompile(`^[0-9a-f]{1,64}$`)

type runDir string

func runsDir(state string) string {
	return filepath.Join(state, "runs")
}

func findRun(state, run string, part int) (runDir, error) {
	if !runID.MatchString(run) {
		return "", fmt.Errorf("%q is not a Run identifier", run)
	}
	return runDir(filepath.Join(runsDir(state), run, strconv.Itoa(part))), nil
}

func (d runDir) file(name string) string { return filepath.Join(string(d), name) }
func (d runDir) request() string         { return d.file("request.json") }
func (d runDir) output() string          { return d.file("output") }
func (d runDir) lock() string            { return d.file("lock") }
func (d runDir) pid() string             { return d.file("pid") }
func (d runDir) heartbeat() string       { return d.file("heartbeat") }
func (d runDir) done() string            { return d.file("done") }

func (d runDir) exists() bool {
	_, err := os.Stat(d.request())
	return err == nil
}

func (d runDir) finished() bool {
	_, err := os.Stat(d.done())
	return err == nil
}

func (d runDir) beat() error {
	now := time.Now()
	return os.Chtimes(d.heartbeat(), now, now)
}

func (d runDir) lastBeat() time.Time {
	info, err := os.Stat(d.heartbeat())
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

func (d runDir) supervised() bool {
	f, err := os.Open(d.lock())
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	return syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) != nil
}

func (d runDir) started() time.Time {
	info, err := os.Stat(d.request())
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

func (d runDir) readRequest() (Request, error) {
	data, err := os.ReadFile(d.request())
	if err != nil {
		return Request{}, err
	}
	var req Request
	return req, json.Unmarshal(data, &req)
}

func (d runDir) remove() {
	_ = os.RemoveAll(string(d))
	_ = os.Remove(filepath.Dir(string(d)))
}

func listRuns(state string) ([]RunInfo, error) {
	dirs, err := filepath.Glob(filepath.Join(runsDir(state), "*", "*"))
	if err != nil {
		return nil, err
	}
	runs := []RunInfo{}
	for _, dir := range dirs {
		d := runDir(dir)
		req, err := d.readRequest()
		if err != nil || !d.supervised() {
			continue
		}
		runs = append(runs, RunInfo{Run: req.Run, Part: req.Part, Dir: req.Dir, Command: req.Command, Finished: d.finished(), From: req.From, Reason: req.Reason, SetupFor: req.SetupFor, Started: d.started()})
	}
	return runs, nil
}

func stopRun(state, run string, interrupt bool) (bool, error) {
	if !runID.MatchString(run) {
		return false, fmt.Errorf("%q is not a Run identifier", run)
	}
	parts, err := filepath.Glob(filepath.Join(runsDir(state), run, "*"))
	if err != nil {
		return false, err
	}
	signal := syscall.SIGTERM
	if interrupt {
		signal = syscall.SIGINT
	}
	found := false
	var stopping []runDir
	for _, dir := range parts {
		d := runDir(dir)
		found = found || d.exists()
		if d.finished() || !d.supervised() {
			continue
		}
		data, err := os.ReadFile(d.pid())
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(string(data))
		if err != nil {
			continue
		}
		if err := syscall.Kill(pid, signal); err != nil {
			continue
		}
		stopping = append(stopping, d)
	}
	deadline := time.Now().Add(stopGrace + 5*time.Second)
	for _, d := range stopping {
		for !d.finished() && d.supervised() && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
	}
	return found, nil
}

func discardRun(state, run, mirror string) (bool, error) {
	if _, err := stopRun(state, run, false); err != nil {
		return false, err
	}
	parts, err := filepath.Glob(filepath.Join(runsDir(state), run, "*"))
	if err != nil {
		return false, err
	}
	for _, dir := range parts {
		if d := runDir(dir); !d.supervised() {
			d.remove()
		}
	}
	if mirror == "" {
		return true, nil
	}
	store := mirrors.NewStore(state, readings.ForMachine(state))
	deadline := time.Now().Add(discardWithin)
	for {
		deleted, err := store.Delete(mirror)
		if err != nil || deleted || time.Now().After(deadline) {
			return deleted, err
		}
		time.Sleep(100 * time.Millisecond)
	}
}
