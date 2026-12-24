package run

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumFF/ibx/internal/availability"
	"github.com/QuantumFF/ibx/internal/chooser"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/machine"
	"github.com/QuantumFF/ibx/internal/remote"
)

func stopOnInterrupt(h helper.Helper, id string) (release func()) {
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	done := make(chan struct{})
	go func() {
		select {
		case <-interrupts:
			signal.Reset(os.Interrupt)
			_, _ = h.Stop(id, true)
		case <-done:
		}
	}()
	return func() {
		close(done)
		signal.Stop(interrupts)
	}
}

type machineAnswer struct {
	machine remote.Machine
	err     error
}

func eachMachine(d dirs.Dirs, ask func(helper.Helper) error) ([]machineAnswer, error) {
	machines, err := machine.Pool(d)
	if err != nil {
		return nil, err
	}
	answers := make([]machineAnswer, len(machines))
	var wg sync.WaitGroup
	for i, m := range machines {
		wg.Go(func() {
			answers[i].machine = m
			h, err := install(m, d)
			if err == nil {
				err = ask(h)
			}
			answers[i].err = err
		})
	}
	wg.Wait()
	return answers, nil
}

func failures(answers []machineAnswer) error {
	var errs []error
	for _, a := range answers {
		if a.err != nil {
			errs = append(errs, a.err)
		}
	}
	return errors.Join(errs...)
}

func Stop(d dirs.Dirs, id string) error {
	var mu sync.Mutex
	var stoppedOn []string
	answers, err := eachMachine(d, func(h helper.Helper) error {
		found, err := h.Stop(id, false)
		if found {
			mu.Lock()
			stoppedOn = append(stoppedOn, h.Machine.Name)
			mu.Unlock()
		}
		return err
	})
	if err != nil {
		return err
	}
	if len(stoppedOn) > 0 {
		return nil
	}
	if err := failures(answers); err != nil {
		return fmt.Errorf("no Machine that answered has the Run %s, and some didn't answer: %w", id, err)
	}
	return fmt.Errorf("no Machine in the Pool has the Run %s", id)
}

func List(d dirs.Dirs, w io.Writer) error {
	var mu sync.Mutex
	lines := map[string][]string{}
	answers, err := eachMachine(d, func(h helper.Helper) error {
		runs, err := h.Runs()
		mu.Lock()
		defer mu.Unlock()
		for _, r := range runs {
			state := "running"
			if r.Finished {
				state = "finished"
			}
			lines[h.Machine.Name] = append(lines[h.Machine.Name], strings.Join([]string{h.Machine.Name, r.Run, state, r.Command}, "\t"))
		}
		return err
	})
	if err != nil {
		return err
	}
	for _, a := range answers {
		for _, line := range lines[a.machine.Name] {
			if _, err := fmt.Fprintln(w, line); err != nil {
				return err
			}
		}
	}
	return failures(answers)
}

type Queued struct {
	Machine  string `json:"machine"`
	Position int    `json:"position"`
	Reason   string `json:"reason"`
	helper.Waiting
}

func Queue(d dirs.Dirs) ([]Queued, error) {
	var mu sync.Mutex
	byMachine := map[string][]Queued{}
	answers, err := eachMachine(d, func(h helper.Helper) error {
		r, err := h.Report()
		mu.Lock()
		defer mu.Unlock()
		for i, w := range r.Queue {
			byMachine[h.Machine.Name] = append(byMachine[h.Machine.Name], Queued{Machine: h.Machine.Name, Position: i + 1, Reason: chooser.Availability(chooserMachine(h.Machine.Name, r, i, chooser.MirrorMissing)), Waiting: w})
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	var queued []Queued
	for _, a := range answers {
		queued = append(queued, byMachine[a.machine.Name]...)
	}
	return queued, failures(answers)
}

func MoveInQueue(d dirs.Dirs, id string, position int) error {
	if position < 1 {
		return fmt.Errorf("the position %d is not a place in the Queue; the first is 1", position)
	}
	var mu sync.Mutex
	moved := false
	answers, err := eachMachine(d, func(h helper.Helper) error {
		r, err := h.Move(id, position)
		if slices.ContainsFunc(r.Queue, func(w helper.Waiting) bool { return w.Run == id }) {
			mu.Lock()
			moved = true
			mu.Unlock()
		}
		return err
	})
	if err != nil {
		return err
	}
	if moved {
		return nil
	}
	if err := failures(answers); err != nil {
		return fmt.Errorf("the Run %s isn't waiting in the Queue of any Machine that answered, and some didn't answer: %w", id, err)
	}
	return fmt.Errorf("the Run %s isn't waiting in the Queue of any Machine in the Pool", id)
}

type MachineStatus struct {
	Name    string         `json:"name"`
	Sender  bool           `json:"sender"`
	Reached bool           `json:"reached"`
	State   string         `json:"state"`
	Room    chooser.Room   `json:"room"`
	Report  *helper.Report `json:"report,omitempty"`
}

func Status(d dirs.Dirs) ([]MachineStatus, error) {
	reports := make(map[string]helper.Report)
	var mu sync.Mutex
	answers, err := eachMachine(d, func(h helper.Helper) error {
		r, err := h.Report()
		if err == nil {
			mu.Lock()
			reports[h.Machine.Name] = r
			mu.Unlock()
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	statuses := make([]MachineStatus, len(answers))
	for i, a := range answers {
		s := MachineStatus{Name: a.machine.Name, Sender: a.machine.Here}
		var m chooser.Machine
		if a.err != nil {
			m = refused(a.machine.Name, a.err)
		} else {
			r := reports[a.machine.Name]
			for i, held := range r.Mirrors {
				if _, checkout, inside := strings.Cut(held.Mirror, d.Mirrors); inside {
					r.Mirrors[i].Mirror = checkout
				}
			}
			if a.machine.Here {
				if err := explainLocal(d.State, r.Local); err != nil {
					return nil, err
				}
			}
			s.Reached, s.Report = true, &r
			m = chooserMachine(a.machine.Name, r, r.Ahead(""), chooser.MirrorMissing)
		}
		if s, found := stallOn(d.State, a.machine); found {
			why := s.Why()
			if m.Unreachable != "" {
				why += "; " + m.Unreachable
			}
			m.Unreachable = why
		}
		s.State, s.Room = chooser.Availability(m), chooser.RoomOn(m)
		statuses[i] = s
	}
	return statuses, nil
}

func (s MachineStatus) Load() string {
	if s.Report == nil {
		return ""
	}
	r := s.Report
	return fmt.Sprintf("load %.1f on %d cores, %s of %s memory free", r.Load, r.Cores, gib(r.Memory.Available), gib(r.Memory.Total))
}

func (s MachineStatus) Current() []helper.RunInfo {
	if s.Report == nil {
		return nil
	}
	var going []helper.RunInfo
	for _, r := range s.Report.Runs {
		if !r.Finished {
			going = append(going, r)
		}
	}
	return going
}

func (s MachineStatus) Local() []availability.LocalCommand {
	if s.Report == nil {
		return nil
	}
	return s.Report.Local
}

func Using(c availability.LocalCommand) string {
	return fmt.Sprintf("%.1f cores, %s of memory", c.Cores, gib(c.Memory))
}

func gib(bytes uint64) string {
	return strconv.FormatFloat(float64(bytes)/(1<<30), 'f', 1, 64) + " GiB"
}
