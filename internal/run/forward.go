package run

import (
	"bufio"
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/report"
)

type forward struct {
	machine remote.Machine
	port    int
	mu      sync.Mutex
	cmd     *exec.Cmd
	closed  bool
	done    chan struct{}
}

func openForward(m remote.Machine, port int) (*forward, error) {
	f := &forward{machine: m, port: port, done: make(chan struct{})}
	cmd, exited, err := f.start()
	if err != nil {
		return nil, err
	}
	f.cmd = cmd
	go f.keepOpen(exited)
	return f, nil
}

func (f *forward) start() (*exec.Cmd, <-chan struct{}, error) {
	cmd := f.machine.Forward(f.port)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if _, err := cmd.StdinPipe(); err != nil {
		return nil, nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("forwarding port %d from the Machine %s: %w", f.port, f.machine.Name, err)
	}
	ready, _ := bufio.NewReader(stdout).ReadString('\n')
	if strings.TrimSpace(ready) != remote.ForwardReady {
		err := cmd.Wait()
		detail := strings.Join(strings.Fields(strings.ReplaceAll(stderr.String(), "\n", "; ")), " ")
		if detail == "" {
			detail = fmt.Sprint(err)
		}
		return nil, nil, fmt.Errorf("can't open port %d on the Sender for the Machine %s: %s", f.port, f.machine.Name, strings.TrimSuffix(detail, ";"))
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	return cmd, exited, nil
}

func (f *forward) keepOpen(exited <-chan struct{}) {
	defer close(f.done)
	told := false
	for {
		<-exited
		for {
			if f.isClosed() {
				return
			}
			if !told {
				report.Say(fmt.Sprintf("the forward of port %d from the Machine %s dropped, so ibx opens it again", f.port, f.machine.Name))
				told = true
			}
			time.Sleep(time.Second)
			if next, ok := f.reopen(); ok {
				exited = next
				break
			}
		}
	}
}

func (f *forward) reopen() (<-chan struct{}, bool) {
	cmd, exited, err := f.start()
	if err != nil {
		return nil, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		_ = cmd.Process.Kill()
		<-exited
		return nil, false
	}
	f.cmd = cmd
	return exited, true
}

func (f *forward) isClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

func (f *forward) close() {
	f.mu.Lock()
	f.closed = true
	_ = f.cmd.Process.Kill()
	f.mu.Unlock()
	<-f.done
}
