package run

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/remote"
)

func isTerminal(f *os.File) bool {
	var state syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&state)))
	return errno == 0
}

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
	machines, err := machines(d)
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
