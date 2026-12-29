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

	"github.com/QuantumFF/ibx/internal/answers"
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

type machineAnswer[T any] struct {
	machine remote.Machine
	value   T
	err     error
}

func eachMachine[T any](d dirs.Dirs, patience answers.Patience[T], about string, ask func(helper.Helper) (T, error)) ([]machineAnswer[T], error) {
	machines, err := machine.Pool(d)
	if err != nil {
		return nil, err
	}
	all := make([]machineAnswer[T], len(machines))
	var wg sync.WaitGroup
	for i, m := range machines {
		wg.Go(func() {
			value, err := patience(m, about, func() (T, error) {
				h, err := install(m, d)
				if err != nil {
					var none T
					return none, err
				}
				return ask(h)
			})
			all[i] = machineAnswer[T]{m, value, err}
		})
	}
	wg.Wait()
	return all, nil
}

func eachReport(d dirs.Dirs, patience answers.Patience[helper.Report]) ([]machineAnswer[helper.Report], error) {
	return eachMachine(d, patience, "", func(h helper.Helper) (helper.Report, error) { return h.Report() })
}

func failures[T any](all []machineAnswer[T]) error {
	var errs []error
	for _, a := range all {
		if a.err != nil {
			errs = append(errs, a.err)
		}
	}
	return errors.Join(errs...)
}

func Stop(d dirs.Dirs, id string) error {
	all, err := eachMachine(d, answers.InFull, "", func(h helper.Helper) (bool, error) { return h.Stop(id, false) })
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(a machineAnswer[bool]) bool { return a.value }) {
		return nil
	}
	if err := failures(all); err != nil {
		return fmt.Errorf("no Machine that answered has the Run %s, and some didn't answer: %w", id, err)
	}
	return fmt.Errorf("no Machine in the Pool has the Run %s", id)
}

func List(d dirs.Dirs, w io.Writer) error {
	all, err := eachMachine(d, answers.InFull, "", helper.Helper.Runs)
	if err != nil {
		return err
	}
	for _, a := range all {
		for _, r := range a.value {
			state := "running"
			if r.Finished {
				state = "finished"
			}
			if _, err := fmt.Fprintln(w, strings.Join([]string{a.machine.Name, r.Run, state, r.Command}, "\t")); err != nil {
				return err
			}
		}
	}
	return failures(all)
}

type Queued struct {
	Machine  string `json:"machine"`
	Position int    `json:"position"`
	Reason   string `json:"reason"`
	helper.Waiting
}

func Queue(d dirs.Dirs, patience answers.Patience[helper.Report]) ([]Queued, error) {
	all, err := eachReport(d, patience)
	if err != nil {
		return nil, err
	}
	var queued []Queued
	for _, a := range all {
		for i, w := range a.value.Queue {
			queued = append(queued, Queued{Machine: a.machine.Name, Position: i + 1, Reason: chooser.Availability(chooserMachine(a.machine.Name, a.value, i, chooser.MirrorMissing)), Waiting: w})
		}
	}
	return queued, failures(all)
}

func MoveInQueue(d dirs.Dirs, id string, position int) error {
	if position < 1 {
		return fmt.Errorf("the position %d is not a place in the Queue; the first is 1", position)
	}
	all, err := eachMachine(d, answers.InFull, "", func(h helper.Helper) (helper.Report, error) { return h.Move(id, position) })
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(a machineAnswer[helper.Report]) bool {
		return slices.ContainsFunc(a.value.Queue, func(w helper.Waiting) bool { return w.Run == id })
	}) {
		return nil
	}
	if err := failures(all); err != nil {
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

func Status(d dirs.Dirs, patience answers.Patience[helper.Report]) ([]MachineStatus, error) {
	all, err := eachReport(d, patience)
	if err != nil {
		return nil, err
	}
	statuses := make([]MachineStatus, len(all))
	for i, a := range all {
		s := MachineStatus{Name: a.machine.Name, Sender: a.machine.Here}
		var m chooser.Machine
		if a.err != nil {
			m = refused(a.machine.Name, a.err)
		} else {
			r := a.value
			r.Mirrors, r.Local = slices.Clone(r.Mirrors), slices.Clone(r.Local)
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
