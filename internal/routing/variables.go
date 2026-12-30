package routing

import (
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

const (
	mostReadings = 16
	wordBreak    = "\x00"
)

func (sc *scan) readings(call *syntax.CallExpr) [][]string {
	readings := [][]string{nil}
	for _, w := range call.Args {
		choices := sc.fields(w)
		if len(readings)*len(choices) > mostReadings {
			choices = [][]string{{""}}
		}
		readings = combine(readings, choices, func(args, fields []string) []string { return slices.Concat(args, fields) })
	}
	return slices.DeleteFunc(readings, func(args []string) bool { return len(args) == 0 })
}

func (sc *scan) fields(w *syntax.Word) [][]string {
	texts := sc.expand(w.Parts, sc.unquoted)
	if len(texts) == 0 {
		return [][]string{{""}}
	}
	choices := make([][]string, len(texts))
	for i, text := range texts {
		choices[i] = []string{text}
		if strings.Contains(text, wordBreak) {
			choices[i] = strings.FieldsFunc(text, func(r rune) bool { return string(r) == wordBreak })
		}
	}
	return choices
}

func (sc *scan) texts(w *syntax.Word) []string {
	return sc.expand(w.Parts, sc.unsplit)
}

func (sc *scan) expand(parts []syntax.WordPart, read func(syntax.WordPart) []string) []string {
	texts := []string{""}
	for _, part := range parts {
		choices := read(part)
		if len(texts)*len(choices) > mostReadings {
			return nil
		}
		texts = combine(texts, choices, func(text, more string) string { return text + more })
	}
	return texts
}

func combine[T any](firsts, seconds []T, join func(T, T) T) []T {
	joined := make([]T, 0, len(firsts)*len(seconds))
	for _, first := range firsts {
		for _, second := range seconds {
			joined = append(joined, join(first, second))
		}
	}
	return joined
}

func (sc *scan) unquoted(part syntax.WordPart) []string {
	p, ok := part.(*syntax.ParamExp)
	if !ok {
		return sc.unsplit(part)
	}
	var texts []string
	for _, value := range sc.values(p) {
		if strings.TrimSpace(value) == "" {
			value = " "
		}
		texts = append(texts, strings.NewReplacer(" ", wordBreak, "\t", wordBreak, "\n", wordBreak).Replace(value))
	}
	return texts
}

func (sc *scan) unsplit(part syntax.WordPart) []string {
	switch p := part.(type) {
	case *syntax.Lit:
		return []string{unescape(p.Value)}
	case *syntax.SglQuoted:
		if !p.Dollar {
			return []string{p.Value}
		}
	case *syntax.DblQuoted:
		return sc.expand(p.Parts, sc.inDoubleQuotes)
	case *syntax.ParamExp:
		return sc.values(p)
	}
	return nil
}

func (sc *scan) inDoubleQuotes(part syntax.WordPart) []string {
	switch p := part.(type) {
	case *syntax.Lit:
		return []string{p.Value}
	case *syntax.ParamExp:
		return sc.values(p)
	}
	return nil
}

func (sc *scan) values(p *syntax.ParamExp) []string {
	if p.Param == nil || p.Excl || p.Length || p.Index != nil || p.Slice != nil || p.Repl != nil || p.Names != 0 || p.Exp != nil {
		return nil
	}
	if p.Param.Value == "PWD" && path.IsAbs(sc.dir) {
		return []string{sc.dir}
	}
	return sc.variables[p.Param.Value]
}

func (sc *scan) assign(assigns []*syntax.Assign) {
	for _, a := range assigns {
		if a.Name == nil || a.Naked {
			continue
		}
		name := a.Name.Value
		var values []string
		switch {
		case a.Index != nil || a.Array != nil:
		case a.Value == nil:
			values = []string{""}
		default:
			values = sc.texts(a.Value)
		}
		if a.Append {
			values = combine(sc.variables[name], values, func(text, more string) string { return text + more })
		}
		sc.set(name, values)
	}
}

func (sc *scan) set(name string, values []string) {
	if len(values) == 0 || len(values) > mostReadings {
		delete(sc.variables, name)
		return
	}
	sc.variables[name] = values
}

func (sc *scan) loopOver(loop syntax.Loop) {
	each, ok := loop.(*syntax.WordIter)
	if !ok || each.Name == nil {
		return
	}
	var values []string
	for _, item := range each.Items {
		if len(sc.expand(item.Parts, sc.unquoted)) == 0 {
			continue
		}
		for _, fields := range sc.fields(item) {
			values = append(values, fields...)
		}
	}
	sc.set(each.Name.Value, values)
}

func (sc *scan) forget(args []string) {
	switch args[0] {
	case "read", "unset", "mapfile", "readarray":
		for _, name := range args[1:] {
			delete(sc.variables, name)
		}
	}
}
