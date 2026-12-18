package helper

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
)

type Request struct {
	Run     string   `json:"run"`
	Part    int      `json:"part"`
	Dir     string   `json:"dir"`
	Command string   `json:"command"`
	Mirror  string   `json:"mirror"`
	Gone    []string `json:"gone,omitempty"`
}

type Result struct {
	Run       string   `json:"run"`
	Part      int      `json:"part"`
	ExitCode  int      `json:"exit_code"`
	Forgotten []string `json:"forgotten,omitempty"`
	Tidying   string   `json:"tidying,omitempty"`
}

type frameKind byte

const (
	frameStdout frameKind = 'o'
	frameStderr frameKind = 'e'
	frameResult frameKind = 'r'
	frameError  frameKind = 'x'
)

const maxFrame = 1 << 20

type frameWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (f frameWriter) write(kind frameKind, payload []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	header := [5]byte{byte(kind)}
	binary.BigEndian.PutUint32(header[1:], uint32(len(payload)))
	if _, err := f.w.Write(header[:]); err != nil {
		return err
	}
	_, err := f.w.Write(payload)
	return err
}

type stream struct {
	frames frameWriter
	kind   frameKind
}

func (s stream) Write(p []byte) (int, error) {
	for rest := p; len(rest) > 0; {
		n := min(len(rest), maxFrame)
		if err := s.frames.write(s.kind, rest[:n]); err != nil {
			return len(p) - len(rest), err
		}
		rest = rest[n:]
	}
	return len(p), nil
}

func readFrame(r io.Reader) (frameKind, []byte, error) {
	var header [5]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, err
	}
	size := binary.BigEndian.Uint32(header[1:])
	if size > maxFrame {
		return 0, nil, fmt.Errorf("the helper sent a frame of %d bytes, more than %d", size, maxFrame)
	}
	payload := make([]byte, size)
	if _, err := io.ReadFull(r, payload); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return 0, nil, err
	}
	return frameKind(header[0]), payload, nil
}
