package availability

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/readings"
)

const (
	IdleAfter   = 10 * time.Minute
	idleBelow   = 0.10
	longestGap  = 2 * time.Minute
	SampleEvery = 30 * time.Second
	commLength  = 15
)

type Meter struct {
	Source  readings.Source
	History string
}

type State struct {
	InUse   bool
	Power   readings.Power
	Running []string
	Local   []LocalCommand
}

type Sample struct {
	At    time.Time             `json:"at"`
	Busy  time.Duration         `json:"busy"`
	Total time.Duration         `json:"total"`
	Runs  map[int]time.Duration `json:"runs,omitempty"`
	Local map[int]time.Duration `json:"local,omitempty"`
}

func (m Meter) Read(supervisors []int, listed []string) (State, error) {
	var s State
	cpu, err := m.Source.CPU()
	if err != nil {
		return s, err
	}
	programs, err := m.Source.Programs()
	if err != nil {
		return s, err
	}
	if s.Power, err = m.Source.Power(); err != nil {
		return s, err
	}
	trees := under(programs, supervisors)
	work := findLocalWork(m.Source, programs, trees)
	sample := Sample{At: m.Source.Now(), Busy: cpu.Busy, Total: cpu.Total, Runs: map[int]time.Duration{}, Local: work.spent()}
	for _, p := range programs {
		if root, ok := trees[p.PID]; ok {
			sample.Runs[root] += p.CPU
		}
	}
	history, err := m.add(sample)
	if err != nil {
		return s, err
	}
	s.InUse = !idle(history)
	s.Running = running(programs, trees, listed)
	s.Local = work.commands(sample.At, sample.Local, comparedWith(history, sample.At))
	return s, nil
}

func Running(source readings.Source, supervisors []int, listed []string) ([]string, error) {
	if len(listed) == 0 {
		return nil, nil
	}
	programs, err := source.Programs()
	if err != nil {
		return nil, err
	}
	return running(programs, under(programs, supervisors), listed), nil
}

func running(programs []readings.Program, ours map[int]int, listed []string) []string {
	var found []string
	for _, name := range listed {
		if slices.ContainsFunc(programs, func(p readings.Program) bool { _, mine := ours[p.PID]; return !mine && named(p, name) }) {
			found = append(found, name)
		}
	}
	return found
}

func named(p readings.Program, name string) bool {
	return p.Name == name || (len(name) > commLength && p.Name == name[:commLength])
}

func under(programs []readings.Program, roots []int) map[int]int {
	children := map[int][]int{}
	for _, p := range programs {
		children[p.PPID] = append(children[p.PPID], p.PID)
	}
	trees := map[int]int{}
	for _, root := range roots {
		if !slices.ContainsFunc(programs, func(p readings.Program) bool { return p.PID == root }) {
			continue
		}
		queue := []int{root}
		for len(queue) > 0 {
			pid := queue[0]
			queue = queue[1:]
			if _, seen := trees[pid]; seen {
				continue
			}
			trees[pid] = root
			queue = append(queue, children[pid]...)
		}
	}
	return trees
}

func idle(history []Sample) bool {
	newest := history[len(history)-1]
	start := -1
	for i, s := range history {
		if !s.At.After(newest.At.Add(-IdleAfter)) {
			start = i
		}
	}
	if start < 0 {
		return false
	}
	for i := start + 1; i < len(history); i++ {
		before, after := history[i-1], history[i]
		total := after.Total - before.Total
		if after.At.Sub(before.At) > longestGap || total < 0 {
			return false
		}
		if total == 0 {
			continue
		}
		var runs time.Duration
		for pid, spent := range after.Runs {
			runs += max(0, spent-before.Runs[pid])
		}
		yours := max(0, after.Busy-before.Busy-runs)
		if float64(yours)/float64(total) >= idleBelow {
			return false
		}
	}
	return true
}

func (m Meter) add(sample Sample) ([]Sample, error) {
	lock, err := os.OpenFile(m.History+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	var history []Sample
	data, err := os.ReadFile(m.History)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if json.Unmarshal(data, &history) != nil {
			history = nil
		}
	}
	if len(history) > 0 && !sample.At.After(history[len(history)-1].At) {
		return history, nil
	}
	history = append(history, sample)
	oldest := sample.At.Add(-IdleAfter - longestGap)
	history = slices.DeleteFunc(history, func(s Sample) bool { return s.At.Before(oldest) })
	for i := range history[:max(0, lastBefore(history, sample.At))] {
		history[i].Local = nil
	}
	return history, write(m.History, history)
}

func write(path string, history []Sample) error {
	data, err := json.Marshal(history)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
