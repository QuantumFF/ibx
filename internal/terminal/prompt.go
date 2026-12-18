package terminal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

type Prompt struct {
	in   *bufio.Reader
	file *os.File
	Out  io.Writer
}

func NewPrompt(in io.Reader, out io.Writer) *Prompt {
	p := &Prompt{in: bufio.NewReader(in), Out: out}
	if f, ok := in.(*os.File); ok && Is(f) {
		p.file = f
	}
	return p
}

func (p *Prompt) Say(text string) error {
	_, err := fmt.Fprintln(p.Out, text)
	return err
}

func (p *Prompt) Line(question string) (string, error) {
	if _, err := io.WriteString(p.Out, question); err != nil {
		return "", err
	}
	return p.read()
}

func (p *Prompt) Secret(question string) (string, error) {
	if _, err := io.WriteString(p.Out, question); err != nil {
		return "", err
	}
	if p.file != nil {
		restore, err := hideInput(p.file)
		if err != nil {
			return "", err
		}
		defer restore()
	}
	answer, err := p.read()
	if p.file != nil {
		_, _ = io.WriteString(p.Out, "\n")
	}
	return answer, err
}

func (p *Prompt) read() (string, error) {
	answer, err := p.in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if err != nil && answer == "" {
		return "", errors.New("the terminal closed before an answer came")
	}
	return strings.TrimRight(answer, "\r\n"), nil
}

func hideInput(f *os.File) (func(), error) {
	var state syscall.Termios
	if err := termios(f, syscall.TCGETS, &state); err != nil {
		return nil, err
	}
	hidden := state
	hidden.Lflag &^= syscall.ECHO
	if err := termios(f, syscall.TCSETS, &hidden); err != nil {
		return nil, err
	}
	return func() { _ = termios(f, syscall.TCSETS, &state) }, nil
}

func termios(f *os.File, request uintptr, state *syscall.Termios) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), request, uintptr(unsafe.Pointer(state))); errno != 0 {
		return errno
	}
	return nil
}
