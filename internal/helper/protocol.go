package helper

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

type Op string

const (
	OpStart    Op = "start"
	OpAttach   Op = "attach"
	OpStop     Op = "stop"
	OpList     Op = "list"
	OpSettings Op = "settings"
	OpReport   Op = "report"
	OpReserve  Op = "reserve"
	OpRelease  Op = "release"
	OpRetry    Op = "retry"
	OpDiscard  Op = "discard"
	OpWait     Op = "wait"
	OpLeave    Op = "leave"
	OpMove     Op = "move"
	OpRead     Op = "read"
	OpEnv      Op = "env"
)

type Request struct {
	Op         Op                `json:"op"`
	State      string            `json:"state"`
	Run        string            `json:"run"`
	Part       int               `json:"part"`
	Dir        string            `json:"dir,omitempty"`
	Command    string            `json:"command,omitempty"`
	Mirrors    string            `json:"mirrors,omitempty"`
	Mirror     string            `json:"mirror,omitempty"`
	Uses       []string          `json:"uses,omitempty"`
	Gone       []string          `json:"gone,omitempty"`
	Checkout   string            `json:"checkout,omitempty"`
	GitDir     string            `json:"git_dir,omitempty"`
	Mirrored   []string          `json:"mirrored,omitempty"`
	InPlace    bool              `json:"in_place,omitempty"`
	Offset     int64             `json:"offset,omitempty"`
	Tail       int64             `json:"tail,omitempty"`
	Interrupt  bool              `json:"interrupt,omitempty"`
	Helpers    string            `json:"helpers,omitempty"`
	Settings   []SettingChange   `json:"settings,omitempty"`
	Seen       int               `json:"seen,omitempty"`
	Short      bool              `json:"short,omitempty"`
	Setup      *SetupMark        `json:"setup,omitempty"`
	SetupFor   string            `json:"setup_for,omitempty"`
	Setups     []string          `json:"setups,omitempty"`
	Sender     bool              `json:"sender,omitempty"`
	Password   string            `json:"password,omitempty"`
	From       string            `json:"from,omitempty"`
	Position   int               `json:"position,omitempty"`
	Repeatable bool              `json:"repeatable,omitempty"`
	Secrets    map[string]string `json:"secrets,omitempty"`
	Reason     string            `json:"reason,omitempty"`
	Machine    string            `json:"machine,omitempty"`
	RunEnv     *string           `json:"run_env,omitempty"`
	Programs   []string          `json:"programs,omitempty"`
}

type Ending string

const (
	Finished    Ending = ""
	Interrupted Ending = "interrupted"
	Stopped     Ending = "stopped"
	Unattended  Ending = "unattended"
	Gone        Ending = "gone"
	Moved       Ending = "moved"
)

type Result struct {
	Run             string        `json:"run"`
	Part            int           `json:"part"`
	ExitCode        int           `json:"exit_code"`
	Ending          Ending        `json:"ending,omitempty"`
	UnattendedLimit time.Duration `json:"unattended_limit,omitempty"`
	Forgotten       []string      `json:"forgotten,omitempty"`
	Tidying         string        `json:"tidying,omitempty"`
	Program         string        `json:"program,omitempty"`
	PeakMemory      uint64        `json:"peak_memory,omitempty"`
}

type StopResult struct {
	Found bool `json:"found"`
}

type DiscardResult struct {
	Deleted bool `json:"deleted"`
}

type RunInfo struct {
	Run      string    `json:"run"`
	Part     int       `json:"part"`
	Dir      string    `json:"dir"`
	Command  string    `json:"command"`
	Finished bool      `json:"finished"`
	From     string    `json:"from,omitempty"`
	Reason   string    `json:"reason,omitempty"`
	SetupFor string    `json:"setup_for,omitempty"`
	Started  time.Time `json:"started,omitzero"`
}

type frameKind byte

const (
	frameStarted   frameKind = 's'
	frameStdout    frameKind = 'o'
	frameStderr    frameKind = 'e'
	frameResult    frameKind = 'r'
	frameError     frameKind = 'x'
	frameHeartbeat frameKind = 'h'
)

const (
	maxFrame    = 1 << 20
	frameHeader = 5
)

const (
	heartbeatEvery = 5 * time.Second
	silentFor      = 20 * time.Second
)

var LostAfter = lostAfter()

type frameWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func newFrameWriter(w io.Writer) frameWriter {
	return frameWriter{mu: &sync.Mutex{}, w: w}
}

func (f frameWriter) write(kind frameKind, payload []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	frame := make([]byte, frameHeader+len(payload))
	frame[0] = byte(kind)
	binary.BigEndian.PutUint32(frame[1:frameHeader], uint32(len(payload)))
	copy(frame[frameHeader:], payload)
	_, err := f.w.Write(frame)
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
	var header [frameHeader]byte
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
