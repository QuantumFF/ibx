package helper

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
)

type Output struct {
	Kept    bool    `json:"kept"`
	Run     RunInfo `json:"run"`
	Result  *Result `json:"result,omitempty"`
	Offset  int64   `json:"offset"`
	Skipped int64   `json:"skipped,omitempty"`
}

type storedFrame struct {
	kind  frameKind
	start int64
	size  int64
}

func readOutput(state, run string, part int, offset, tail int64, frames frameWriter) error {
	d, err := findRun(state, run, part)
	if err != nil {
		return err
	}
	req, err := d.readRequest()
	if err != nil {
		return reply(frames, Output{Offset: offset})
	}
	o := Output{Kept: true, Offset: offset, Run: RunInfo{Run: req.Run, Part: req.Part, Dir: req.Dir, Command: req.Command, Finished: d.finished(), From: req.From, Reason: req.Reason, SetupFor: req.SetupFor, Started: d.started()}}
	file, err := os.Open(d.output())
	if err != nil {
		return reply(frames, o)
	}
	defer func() { _ = file.Close() }()
	stored, err := scanFrames(file, offset)
	if err != nil {
		return err
	}
	cut := tailStart(stored, tail)
	for _, f := range stored {
		payload := make([]byte, f.size)
		if _, err := file.ReadAt(payload, f.start+frameHeader); err != nil {
			return fmt.Errorf("the Run's output: %w", err)
		}
		o.Offset = f.start + frameHeader + f.size
		switch f.kind {
		case frameStdout, frameStderr:
			if skip := cut - f.start - frameHeader; skip > 0 {
				kept := fromLine(payload[min(skip, f.size):])
				o.Skipped += f.size - int64(len(kept))
				payload = kept
			}
			if len(payload) > 0 {
				if err := frames.write(f.kind, payload); err != nil {
					return err
				}
			}
		case frameResult:
			var result Result
			if err := json.Unmarshal(payload, &result); err != nil {
				return fmt.Errorf("the Run's result: %w", err)
			}
			o.Result = &result
		}
	}
	return reply(frames, o)
}

func scanFrames(file *os.File, offset int64) ([]storedFrame, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	var stored []storedFrame
	pos := offset
	for {
		var header [frameHeader]byte
		if _, err := file.ReadAt(header[:], pos); err != nil {
			return stored, ignoreEOF(err)
		}
		size := int64(binary.BigEndian.Uint32(header[1:]))
		if size > maxFrame {
			return nil, fmt.Errorf("the Run's output has a frame of %d bytes at %d", size, pos)
		}
		if pos+frameHeader+size > info.Size() {
			return stored, nil
		}
		stored = append(stored, storedFrame{kind: frameKind(header[0]), start: pos, size: size})
		pos += frameHeader + size
	}
}

func tailStart(stored []storedFrame, tail int64) int64 {
	if tail <= 0 {
		return 0
	}
	left := tail
	for i := len(stored) - 1; i >= 0; i-- {
		f := stored[i]
		if f.kind != frameStdout && f.kind != frameStderr {
			continue
		}
		if f.size >= left {
			return f.start + frameHeader + f.size - left
		}
		left -= f.size
	}
	return 0
}

func fromLine(payload []byte) []byte {
	if i := bytes.IndexByte(payload, '\n'); i >= 0 && i < len(payload)-1 {
		return payload[i+1:]
	}
	return payload
}
