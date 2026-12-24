package harness

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

type Terminal struct {
	master *os.File
	cmd    *exec.Cmd
	mu     sync.Mutex
	output bytes.Buffer
	copied chan struct{}
	ended  chan struct{}
	err    error
}

func StartInTerminal(t testing.TB, cmd *exec.Cmd) *Terminal {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("opening a terminal: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })
	unlock := int32(0)
	if err := ioctl(master, syscall.TIOCSPTLCK, unsafe.Pointer(&unlock)); err != nil {
		t.Fatalf("unlocking the terminal: %v", err)
	}
	var number uint32
	if err := ioctl(master, syscall.TIOCGPTN, unsafe.Pointer(&number)); err != nil {
		t.Fatalf("numbering the terminal: %v", err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("opening the terminal's other end: %v", err)
	}
	defer func() { _ = slave.Close() }()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		t.Fatalf("%s: %v", cmd, err)
	}
	term := &Terminal{master: master, cmd: cmd, copied: make(chan struct{}), ended: make(chan struct{})}
	go func() {
		defer close(term.copied)
		_, _ = io.Copy(term, master)
	}()
	go func() {
		defer close(term.ended)
		term.err = cmd.Wait()
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-term.ended
	})
	return term
}

func ioctl(f *os.File, request uintptr, arg unsafe.Pointer) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), request, uintptr(arg)); errno != 0 {
		return errno
	}
	return nil
}

func (term *Terminal) Write(p []byte) (int, error) {
	term.mu.Lock()
	defer term.mu.Unlock()
	return term.output.Write(p)
}

func (term *Terminal) PressCtrlC(t testing.TB) {
	t.Helper()
	if _, err := term.master.Write([]byte{0x03}); err != nil {
		t.Fatal(err)
	}
}

func (term *Terminal) Type(t testing.TB, text string) {
	t.Helper()
	if _, err := term.master.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
}

func (term *Terminal) Wait() (exit int, output string, err error) {
	<-term.ended
	err = term.err
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		exit, err = exitErr.ExitCode(), nil
	}
	<-term.copied
	term.mu.Lock()
	defer term.mu.Unlock()
	return exit, term.output.String(), err
}

func (term *Terminal) WaitFor(t testing.TB, text string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		term.mu.Lock()
		seen := strings.Contains(term.output.String(), text)
		term.mu.Unlock()
		if seen {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	term.mu.Lock()
	defer term.mu.Unlock()
	t.Fatalf("the terminal never showed %q:\n%s", text, term.output.String())
}

func (term *Terminal) Output() string {
	term.mu.Lock()
	defer term.mu.Unlock()
	return term.output.String()
}
