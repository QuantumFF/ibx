package mirrorpath

import (
	"io"
	"strings"

	"github.com/QuantumFF/ibx/internal/replace"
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

type Output = replace.Writer

func (m Map) Output(w io.Writer) *Output {
	pairs := make([]replace.Pair, len(m.Mirrors))
	for i, mirrors := range m.Mirrors {
		pairs[i] = replace.Pair{Old: strings.TrimSuffix(mirrors, "/") + "/", New: "/"}
	}
	return replace.NewWriter(w, pairs...)
}
