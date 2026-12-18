package replace

import (
	"bytes"
	"io"
	"strings"
)

type Pair struct {
	Old string
	New string
}

type Writer struct {
	w     io.Writer
	pairs []Pair
	held  []byte
}

func NewWriter(w io.Writer, pairs ...Pair) *Writer {
	r := &Writer{w: w}
	for _, p := range pairs {
		if p.Old != "" {
			r.pairs = append(r.pairs, p)
		}
	}
	return r
}

func (r *Writer) Write(p []byte) (int, error) {
	if len(r.pairs) == 0 {
		return r.w.Write(p)
	}
	r.held = append(r.held, p...)
	out, rest := r.replace(r.held, false)
	r.held = append(r.held[:0], rest...)
	if _, err := r.w.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (r *Writer) Flush() error {
	if len(r.held) == 0 {
		return nil
	}
	out, _ := r.replace(r.held, true)
	_, err := r.w.Write(out)
	r.held = r.held[:0]
	return err
}

func (r *Writer) replace(b []byte, final bool) (out, rest []byte) {
	start := 0
	for i := 0; i < len(b); {
		pair, undecided := r.at(b[i:])
		switch {
		case undecided && !final:
			return append(out, b[start:i]...), b[i:]
		case pair != nil:
			out = append(append(out, b[start:i]...), pair.New...)
			i += len(pair.Old)
			start = i
		default:
			i++
		}
	}
	return append(out, b[start:]...), nil
}

func (r *Writer) at(b []byte) (longest *Pair, undecided bool) {
	for i := range r.pairs {
		p := &r.pairs[i]
		if p.Old[0] != b[0] {
			continue
		}
		switch {
		case len(b) < len(p.Old) && strings.HasPrefix(p.Old, string(b)):
			undecided = true
		case bytes.HasPrefix(b, []byte(p.Old)) && (longest == nil || len(p.Old) > len(longest.Old)):
			longest = p
		}
	}
	return longest, undecided
}

func String(s string, pairs ...Pair) string {
	var b bytes.Buffer
	w := NewWriter(&b, pairs...)
	_, _ = w.Write([]byte(s))
	_ = w.Flush()
	return b.String()
}
