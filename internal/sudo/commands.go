package sudo

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

type statement struct {
	text string
	bare *syntax.Word
}

func statements(script string) ([]statement, error) {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(script), "")
	if err != nil {
		return nil, err
	}
	var found []statement
	syntax.Walk(file, func(node syntax.Node) bool {
		stmt, ok := node.(*syntax.Stmt)
		if !ok {
			return true
		}
		call, ok := stmt.Cmd.(*syntax.CallExpr)
		if !ok || !runsSudo(call.Args) {
			return true
		}
		end := stmt.End().Offset()
		for _, r := range stmt.Redirs {
			if r.Hdoc != nil {
				end = max(end, r.Hdoc.End().Offset())
			}
		}
		s := statement{text: strings.TrimRight(script[stmt.Pos().Offset():end], "; \t")}
		if isBareSudo(call.Args[0]) {
			s.bare = call.Args[0]
		}
		found = append(found, s)
		return true
	})
	return found, nil
}

func isBareSudo(w *syntax.Word) bool {
	if len(w.Parts) != 1 {
		return false
	}
	lit, ok := w.Parts[0].(*syntax.Lit)
	return ok && lit.Value == "sudo"
}

func Commands(script string) ([]string, error) {
	found, err := statements(script)
	if err != nil {
		return nil, err
	}
	var commands []string
	for _, s := range found {
		if !slices.Contains(commands, s.text) {
			commands = append(commands, s.text)
		}
	}
	return commands, nil
}

func Rewrite(script, function string) (string, error) {
	found, err := statements(script)
	if err != nil {
		return "", err
	}
	var bare []*syntax.Word
	for _, s := range found {
		if s.bare != nil {
			bare = append(bare, s.bare)
		}
	}
	slices.SortFunc(bare, func(a, b *syntax.Word) int { return cmp.Compare(a.Pos().Offset(), b.Pos().Offset()) })
	var b strings.Builder
	var at uint
	for _, word := range bare {
		b.WriteString(script[at:word.Pos().Offset()])
		b.WriteString(function)
		at = word.End().Offset()
	}
	b.WriteString(script[at:])
	return b.String(), nil
}

func runsSudo(args []*syntax.Word) bool {
	words := make([]string, len(args))
	for i, w := range args {
		words[i] = literal(w)
	}
	for len(words) > 0 {
		var o options
		switch path.Base(words[0]) {
		case "sudo", "doas":
			return true
		case "command":
			if o = parseOptions(words[1:], ""); strings.ContainsAny(o.flags, "vV") {
				return false
			}
		case "exec":
			o = parseOptions(words[1:], "a")
		case "env":
			o = parseOptions(words[1:], "uCS", "--unset", "--chdir", "--split-string")
			for len(o.rest) > 0 && strings.Contains(o.rest[0], "=") && !strings.HasPrefix(o.rest[0], "=") {
				o.rest = o.rest[1:]
			}
			if split, ok := o.values['S']; ok {
				o.rest = append(strings.Fields(split), o.rest...)
			}
		case "echo", "printf":
			return false
		default:
			return slices.ContainsFunc(words, func(w string) bool {
				name := path.Base(w)
				return name == "sudo" || name == "doas"
			})
		}
		words = o.rest
	}
	return false
}

type options struct {
	flags  string
	values map[byte]string
	rest   []string
}

func parseOptions(words []string, withValue string, longWithValue ...string) options {
	o := options{values: map[byte]string{}}
	for len(words) > 0 && strings.HasPrefix(words[0], "-") && words[0] != "-" {
		word := words[0]
		words = words[1:]
		switch {
		case word == "--":
			o.rest = words
			return o
		case strings.HasPrefix(word, "--"):
			if slices.Contains(longWithValue, word) && len(words) > 0 {
				words = words[1:]
			}
			continue
		}
		for i := 1; i < len(word); i++ {
			flag := word[i]
			o.flags += string(flag)
			if !strings.ContainsRune(withValue, rune(flag)) {
				continue
			}
			if value := word[i+1:]; value != "" {
				o.values[flag] = value
			} else if len(words) > 0 {
				o.values[flag], words = words[0], words[1:]
			}
			break
		}
	}
	o.rest = words
	return o
}

func literal(w *syntax.Word) string {
	var b strings.Builder
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			b.WriteString(unescape(p.Value))
		case *syntax.SglQuoted:
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, inner := range p.Parts {
				lit, ok := inner.(*syntax.Lit)
				if !ok {
					return ""
				}
				b.WriteString(lit.Value)
			}
		default:
			return ""
		}
	}
	return b.String()
}

func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
