package nocomments

import (
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	generatedHeader = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)
	scriptSuffixes  = []string{".ts", ".tsx"}
	slashedSuffixes = []string{".ts", ".tsx", ".css"}
	beforeRegexp    = []string{"return", "typeof", "instanceof", "in", "of", "new", "delete", "void", "throw", "case", "do", "else", "yield", "await"}
)

type slashed struct {
	filename string
	src      string
	script   bool
	found    []Comment
	lastLine int
	prev     byte
	word     string
}

func FindSlashed(filename string, src []byte) []Comment {
	s := string(src)
	first, _, _ := strings.Cut(s, "\n")
	if generatedHeader.MatchString(strings.TrimSpace(first)) {
		return nil
	}
	f := &slashed{filename: filename, src: s, script: slices.Contains(scriptSuffixes, filepath.Ext(filename))}
	f.code(0, false)
	return f.found
}

func (f *slashed) code(i int, substitution bool) int {
	s := f.src
	depth := 0
	for i < len(s) {
		ch := s[i]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n':
			i++
			continue
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				end = len(s) - i - 4
			}
			f.report(i, s[i:i+2+end+2])
			i += 2 + end + 2
			continue
		case f.script && strings.HasPrefix(s[i:], "//"):
			end := lineEnd(s, i)
			f.report(i, s[i:end])
			i = end
			continue
		case ch == '"' || ch == '\'':
			i = quoted(s, i)
			f.prev, f.word = '"', ""
			continue
		case f.script && ch == '`':
			i = f.template(i + 1)
			f.prev, f.word = '"', ""
			continue
		case f.script && ch == '/' && f.regexpMayStart():
			if end, ok := regexpEnd(s, i); ok {
				i = end
				f.prev, f.word = '"', ""
				continue
			}
		case isWordByte(ch):
			start := i
			for i < len(s) && isWordByte(s[i]) {
				i++
			}
			f.prev, f.word = 'a', s[start:i]
			continue
		case ch == '{':
			depth++
		case ch == '}':
			if substitution && depth == 0 {
				return i + 1
			}
			depth--
		}
		f.prev, f.word = ch, ""
		i++
	}
	return i
}

func (f *slashed) template(i int) int {
	s := f.src
	for i < len(s) {
		switch {
		case s[i] == '\\':
			i += 2
		case s[i] == '`':
			return i + 1
		case strings.HasPrefix(s[i:], "${"):
			i = f.code(i+2, true)
		default:
			i++
		}
	}
	return i
}

func (f *slashed) regexpMayStart() bool {
	if f.prev == 'a' {
		return slices.Contains(beforeRegexp, f.word)
	}
	return !strings.ContainsRune(`")]}<0`, rune(f.prev))
}

func regexpEnd(s string, i int) (int, bool) {
	class := false
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case '\n':
			return 0, false
		case '\\':
			j++
		case '[':
			class = true
		case ']':
			class = false
		case '/':
			if !class {
				j++
				for j < len(s) && isWordByte(s[j]) {
					j++
				}
				return j, true
			}
		}
	}
	return 0, false
}

func quoted(s string, i int) int {
	quote := s[i]
	j := i + 1
	for j < len(s) && s[j] != quote && s[j] != '\n' {
		if s[j] == '\\' {
			j++
		}
		j++
	}
	return j + 1
}

func isWordByte(b byte) bool {
	return b == '_' || b == '$' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= 0x80
}

func (f *slashed) report(i int, text string) {
	line := 1 + strings.Count(f.src[:i], "\n")
	lineStart := strings.LastIndexByte(f.src[:i], '\n') + 1
	alone := strings.TrimSpace(f.src[lineStart:i]) == ""
	defer func() {
		f.lastLine = 0
		if alone && strings.HasPrefix(text, "//") {
			f.lastLine = line
		}
	}()
	if alone && f.lastLine > 0 && f.lastLine == line-1 {
		return
	}
	first, _, _ := strings.Cut(text, "\n")
	f.found = append(f.found, Comment{Pos: token.Position{Filename: f.filename, Line: line, Column: i - lineStart + 1}, Text: first})
}
