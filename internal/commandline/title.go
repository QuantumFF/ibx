package commandline

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"mvdan.cc/sh/v3/syntax"
)

const (
	titleSteps  = 3
	titleLength = 240
)

var preparing = []string{
	"cd", "set", "export", "unset", "pwd", "mkdir", "rm", "cp", "mv", "ln", "touch", "echo", "printf", "true", "false", ":", "sleep",
	"source", ".", "test", "[", "cat", "tail", "head", "ls", "trap", "wait", "kill", "exit", "return", "umask", "shopt", "local", "read",
}

var wrapping = []string{"env", "timeout", "nice", "nohup", "command", "exec", "time", "stdbuf", "chrt", "ionice"}

var plainWord = regexp.MustCompile(`^[a-z][a-z0-9:_-]*$`)

func Title(command string) string {
	steps := steps(command)
	if len(steps) == 0 {
		return shorten(firstLine(command))
	}
	var parts []string
	for _, s := range steps {
		if line := strings.Join(s, " "); !slices.Contains(parts, line) {
			parts = append(parts, line)
		}
	}
	title := strings.Join(parts[:min(titleSteps, len(parts))], " && ")
	if len(parts) > titleSteps {
		title += " && …"
	}
	return shorten(title)
}

func Kind(command string) string {
	steps := steps(command)
	if len(steps) == 0 {
		return shorten(firstLine(command))
	}
	forms := Forms(steps[0])
	args := forms[len(forms)-1]
	if len(args) == 0 {
		args = steps[0]
	}
	switch {
	case len(args) > 2 && args[1] == "-m":
		return strings.Join(args[:3], " ")
	case len(args) > 1 && plainWord.MatchString(args[1]):
		return strings.Join(args[:2], " ")
	}
	return args[0]
}

func steps(command string) [][]string {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil {
		return nil
	}
	var all, working [][]string
	collect := func(args []string) {
		if len(args) == 0 {
			return
		}
		all = append(all, args)
		if !slices.Contains(preparing, path.Base(args[0])) {
			working = append(working, args)
		}
	}
	var walk func([]*syntax.Stmt)
	var visit func(syntax.Command)
	visit = func(c syntax.Command) {
		switch c := c.(type) {
		case *syntax.CallExpr:
			collect(unwrapped(printed(c.Args)))
		case *syntax.BinaryCmd:
			visit(c.X.Cmd)
			if c.Op == syntax.AndStmt || c.Op == syntax.OrStmt {
				visit(c.Y.Cmd)
			}
		case *syntax.Subshell:
			walk(c.Stmts)
		case *syntax.Block:
			walk(c.Stmts)
		case *syntax.IfClause:
			walk(c.Cond)
			walk(c.Then)
		case *syntax.WhileClause:
			walk(c.Do)
		case *syntax.ForClause:
			walk(c.Do)
		case *syntax.TimeClause:
			if c.Stmt != nil {
				visit(c.Stmt.Cmd)
			}
		}
	}
	walk = func(stmts []*syntax.Stmt) {
		for _, s := range stmts {
			visit(s.Cmd)
		}
	}
	walk(file.Stmts)
	if len(working) > 0 {
		return working
	}
	return all
}

func printed(words []*syntax.Word) []string {
	printer := syntax.NewPrinter(syntax.SingleLine(true))
	args := make([]string, len(words))
	for i, w := range words {
		var b strings.Builder
		if printer.Print(&b, w) != nil {
			return nil
		}
		args[i] = strings.Join(strings.Fields(b.String()), " ")
	}
	return args
}

func unwrapped(args []string) []string {
	for range maxSteps {
		if len(args) == 0 || !slices.Contains(wrapping, path.Base(args[0])) {
			break
		}
		next := Next(args)
		if len(next) == 0 {
			break
		}
		args = next
	}
	return args
}

func firstLine(command string) string {
	for line := range strings.Lines(command) {
		if line = strings.TrimSpace(line); line != "" {
			return strings.Join(strings.Fields(line), " ")
		}
	}
	return ""
}

func shorten(title string) string {
	if utf8.RuneCountInString(title) <= titleLength {
		return title
	}
	return string([]rune(title)[:titleLength-1]) + "…"
}
