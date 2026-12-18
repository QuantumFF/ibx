package helper

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	QueueFolder    = "queue"
	RenewWaitEvery = 2 * time.Second
)

var waitingLasts = 30 * time.Second

type Waiting struct {
	Run      string    `json:"run"`
	Command  string    `json:"command"`
	Checkout string    `json:"checkout"`
	From     string    `json:"from"`
	Since    time.Time `json:"since"`
	Order    int64     `json:"order"`
}

func queueDir(state string) string {
	return filepath.Join(state, QueueFolder)
}

func waitingOf(state, run string) (string, error) {
	if _, err := findRun(state, run, 0); err != nil {
		return "", err
	}
	return filepath.Join(queueDir(state), run), nil
}

func (r Report) Ahead(run string) int {
	i := slices.IndexFunc(r.Queue, func(w Waiting) bool { return w.Run == run })
	if i < 0 {
		return len(r.Queue)
	}
	return i
}

func waitInQueue(req Request) (Report, error) {
	path, err := waitingOf(req.State, req.Run)
	if err != nil {
		return Report{}, err
	}
	if err := os.MkdirAll(queueDir(req.State), 0o700); err != nil {
		return Report{}, err
	}
	err = withStartLock(req.State, func() error {
		now := time.Now()
		if err := os.Chtimes(path, now, now); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return writeWaiting(path, Waiting{Run: req.Run, Command: req.Command, Checkout: req.Checkout, From: req.From, Since: now, Order: now.UnixNano()})
	})
	if err != nil {
		return Report{}, err
	}
	return report(req.State, nil)
}

func leaveQueue(state, run string) error {
	path, err := waitingOf(state, run)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func moveInQueue(state, run string, position int) (Report, error) {
	if _, err := waitingOf(state, run); err != nil {
		return Report{}, err
	}
	err := withStartLock(state, func() error {
		waiting, err := queue(state)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(waiting, func(w Waiting) bool { return w.Run == run })
		if i < 0 {
			return nil
		}
		orders := make([]int64, len(waiting))
		for j, w := range waiting {
			orders[j] = w.Order
		}
		moved := waiting[i]
		waiting = slices.Delete(waiting, i, i+1)
		waiting = slices.Insert(waiting, min(max(position, 1), len(waiting)+1)-1, moved)
		for j, w := range waiting {
			if w.Order == orders[j] {
				continue
			}
			w.Order = orders[j]
			if err := writeWaiting(filepath.Join(queueDir(state), w.Run), w); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Report{}, err
	}
	return report(state, nil)
}

func writeWaiting(path string, w Waiting) error {
	data, err := json.Marshal(w)
	if err != nil {
		return err
	}
	temp := path + ".new"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

func queue(state string) ([]Waiting, error) {
	entries, err := os.ReadDir(queueDir(state))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var waiting []Waiting
	for _, e := range entries {
		if !runID.MatchString(e.Name()) {
			continue
		}
		path := filepath.Join(queueDir(state), e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		if time.Since(info.ModTime()) >= waitingLasts {
			_ = os.Remove(path)
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var w Waiting
		if json.Unmarshal(data, &w) != nil || w.Run != e.Name() {
			continue
		}
		waiting = append(waiting, w)
	}
	slices.SortFunc(waiting, func(a, b Waiting) int { return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Run, b.Run)) })
	return waiting, nil
}

func withStartLock(state string, do func() error) error {
	unlock, err := lockFile(filepath.Join(state, StartLockFile))
	if err != nil {
		return err
	}
	defer unlock()
	return do()
}
