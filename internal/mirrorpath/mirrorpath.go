package mirrorpath

import (
	"bytes"
	"io"
	"strings"
)

type Map struct {
	Mirrors []string
	Roots   []string
}

func (m Map) Path(senderPath string) string {
	if len(m.Mirrors) == 0 {
		return senderPath
	}
	return m.Mirrors[0] + senderPath
}

func (m Map) Command(command string) string {
	var out strings.Builder
	for i := 0; i < len(command); {
		if root := m.rootAt(command, i); root != "" {
			out.WriteString(m.Path(root))
			i += len(root)
			continue
		}
		out.WriteByte(command[i])
		i++
	}
	return out.String()
}

func (m Map) rootAt(command string, i int) string {
	if i > 0 && (nameByte(command[i-1]) || command[i-1] == '/') {
		return ""
	}
	for _, root := range m.Roots {
		end := i + len(root)
		if strings.HasPrefix(command[i:], root) && (end == len(command) || !nameByte(command[end])) {
			return root
		}
	}
	return ""
}

func nameByte(b byte) bool {
	switch {
	case 'a' <= b && b <= 'z', 'A' <= b && b <= 'Z', '0' <= b && b <= '9':
		return true
	}
	return strings.IndexByte("._-+@~%,", b) >= 0
}

type Output struct {
	w        io.Writer
	patterns [][]byte
	held     []byte
}

func (m Map) Output(w io.Writer) *Output {
	o := &Output{w: w}
	for _, mirrors := range m.Mirrors {
		o.patterns = append(o.patterns, []byte(strings.TrimSuffix(mirrors, "/")+"/"))
	}
	return o
}

func (o *Output) Write(p []byte) (int, error) {
	o.held = append(o.held, p...)
	var out []byte
	rest := o.held
	for {
		at, pattern := o.next(rest)
		if pattern == nil {
			break
		}
		out = append(out, rest[:at]...)
		out = append(out, '/')
		rest = rest[at+len(pattern):]
	}
	keep := o.partial(rest)
	out = append(out, rest[:len(rest)-keep]...)
	o.held = append(o.held[:0], rest[len(rest)-keep:]...)
	if _, err := o.w.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (o *Output) Flush() error {
	_, err := o.w.Write(o.held)
	o.held = o.held[:0]
	return err
}

func (o *Output) next(b []byte) (int, []byte) {
	first, found := -1, []byte(nil)
	for _, pattern := range o.patterns {
		if at := bytes.Index(b, pattern); at >= 0 && (first < 0 || at < first) {
			first, found = at, pattern
		}
	}
	return first, found
}

func (o *Output) partial(b []byte) int {
	longest := 0
	for _, pattern := range o.patterns {
		for n := min(len(pattern)-1, len(b)); n > longest; n-- {
			if bytes.HasPrefix(pattern, b[len(b)-n:]) {
				longest = n
				break
			}
		}
	}
	return longest
}
