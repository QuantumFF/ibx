package routing

import (
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

type Pieces struct {
	Before string
	Sent   string
	After  string
}

func (p Pieces) whole() bool {
	return p.Before == "" && p.After == ""
}

type step struct {
	stmt      *syntax.Stmt
	statement int
	joinedBy  syntax.BinCmdOperator
	heavy     bool
}

var (
	readers       = []string{"cat", "ls", "head", "tail", "wc", "rg", "grep", "diff", "cut", "sort", "uniq", "tr", "pwd", "test", "[", "sed"}
	inlineEditors = []string{"python", "python3"}
	leavesShell   = []string{"exit", "exec", "return", "break", "continue"}
	changesShell  = []string{
		"cd", "pushd", "popd", "set", "shopt", "export", "unset", "source", ".", "eval", "alias", "unalias",
		"umask", "ulimit", "trap", "read", "mapfile", "readarray",
	}
)

func (sc *scan) split(file *syntax.File, command string) (Pieces, bool) {
	if sc.place.OnlyWholeCalls || sc.onDisk.heavy != "" || dependsOnOneShell(file) || !sc.writesOnlyCopiedFiles(file) {
		return Pieces{}, false
	}
	steps := stepsOf(file)
	first, last, heavyCommands := -1, -1, 0
	for i := range steps {
		inside := sc.alone(steps[i].stmt, command)
		if inside.heavy == "" {
			continue
		}
		heavyCommands += len(inside.heavyIn)
		steps[i].heavy = true
		if first < 0 {
			first = i
		}
		last = i
	}
	if first < 0 || heavyCommands != len(sc.heavyIn) || !standsAlone(steps, first, last) {
		return Pieces{}, false
	}
	for _, s := range steps[:first] {
		if !sc.staysBefore(s.stmt) {
			return Pieces{}, false
		}
	}
	for _, s := range steps[first : last+1] {
		if sc.alone(s.stmt, command).local != "" || !sc.canLeave(s.stmt) {
			return Pieces{}, false
		}
	}
	for _, s := range steps[last+1:] {
		if !sc.staysAfter(s.stmt) {
			return Pieces{}, false
		}
	}
	start, end := int(steps[first].stmt.Pos().Offset()), endOf(steps[last].stmt)
	if holdsHeredoc(file, start, end) {
		return Pieces{}, false
	}
	return Pieces{Before: command[:start], Sent: command[start:end], After: command[end:]}, true
}

func stepsOf(file *syntax.File) []step {
	var steps []step
	var add func(stmt *syntax.Stmt, statement int, joinedBy syntax.BinCmdOperator)
	add = func(stmt *syntax.Stmt, statement int, joinedBy syntax.BinCmdOperator) {
		list, ok := stmt.Cmd.(*syntax.BinaryCmd)
		if !ok || len(stmt.Redirs) > 0 || (list.Op != syntax.AndStmt && list.Op != syntax.OrStmt) {
			steps = append(steps, step{stmt: stmt, statement: statement, joinedBy: joinedBy})
			return
		}
		add(list.X, statement, joinedBy)
		add(list.Y, statement, list.Op)
	}
	for i, stmt := range file.Stmts {
		add(stmt, i, 0)
	}
	return steps
}

func standsAlone(steps []step, first, last int) bool {
	if first == last {
		return true
	}
	startsStatement := steps[first].joinedBy == 0
	endsStatement := last == len(steps)-1 || steps[last+1].joinedBy == 0
	if steps[first].statement != steps[last].statement {
		return startsStatement && endsStatement
	}
	if startsStatement {
		return true
	}
	return !slices.ContainsFunc(steps[:last+1], func(s step) bool {
		return s.statement == steps[first].statement && s.joinedBy == syntax.OrStmt
	})
}

func (sc *scan) alone(stmt *syntax.Stmt, command string) scan {
	place := sc.place
	place.Read = nil
	inside := newScan(sc.settings, place)
	inside.file(&syntax.File{Stmts: []*syntax.Stmt{stmt}}, command, 0)
	return inside
}

func dependsOnOneShell(file *syntax.File) bool {
	found := false
	syntax.Walk(file, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Stmt:
			found = found || n.Background || n.Coprocess
		case *syntax.ParamExp:
			found = found || n.Param != nil && n.Param.Value == "PIPESTATUS"
		}
		return !found
	})
	return found
}

func (sc *scan) writesOnlyCopiedFiles(file *syntax.File) bool {
	known := true
	syntax.Walk(file, func(n syntax.Node) bool {
		if r, ok := n.(*syntax.Redirect); ok && writesFile(r.Op) && len(sc.texts(r.Word)) == 0 {
			known = false
		}
		return known
	})
	if !known {
		return false
	}
	for written := range sc.written {
		if !sc.isCopied(written) {
			return false
		}
	}
	return true
}

func writesFile(op syntax.RedirOperator) bool {
	return slices.Contains([]syntax.RedirOperator{
		syntax.RdrOut, syntax.AppOut, syntax.RdrClob, syntax.RdrInOut, syntax.RdrAll, syntax.AppAll,
	}, op)
}

func (sc *scan) isCopied(name string) bool {
	file := sc.resolve(name)
	return strings.HasPrefix(file, "/dev/") || sc.place.Copied == nil || sc.place.Copied(file)
}

func (sc *scan) staysBefore(stmt *syntax.Stmt) bool {
	return sc.onlyCalls(stmt, func(args []string) bool {
		name := path.Base(args[0])
		if slices.Contains(inlineEditors, name) {
			return len(args) > 1 && (args[1] == "-" || args[1] == "-c")
		}
		if name == "git" {
			return !slices.Contains(args, "submodule")
		}
		return name == "cd" || staysAnywhere(name)
	})
}

func (sc *scan) staysAfter(stmt *syntax.Stmt) bool {
	return sc.onlyCalls(stmt, func(args []string) bool {
		name := path.Base(args[0])
		switch {
		case name == "cd":
			return true
		case name == "git":
			return !slices.Contains(args, "add") || !slices.Contains(args, "-f") && !slices.Contains(args, "--force")
		case slices.Contains(readers, name):
			return !slices.ContainsFunc(args[1:], func(arg string) bool {
				return arg == "" || !strings.HasPrefix(arg, "-") && !sc.isCopied(arg)
			})
		}
		return staysAnywhere(name)
	})
}

func staysAnywhere(name string) bool {
	return slices.Contains(readers, name) ||
		slices.Contains(sameInEveryFolder, name) && !slices.Contains(changesShell, name)
}

func (sc *scan) onlyCalls(stmt *syntax.Stmt, allowed func([]string) bool) bool {
	ok := true
	syntax.Walk(stmt, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.DeclClause, *syntax.FuncDecl:
			ok = false
		case *syntax.CallExpr:
			readings := sc.readings(n)
			ok = ok && len(readings) > 0 && !slices.ContainsFunc(readings, func(args []string) bool { return !allowed(args) })
		}
		return ok
	})
	return ok
}

func (sc *scan) canLeave(stmt *syntax.Stmt) bool {
	ok := true
	syntax.Walk(stmt, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Subshell, *syntax.CmdSubst:
			ok = ok && sc.namesOnlyCopiedFiles(n)
			return false
		case *syntax.DeclClause, *syntax.FuncDecl:
			ok = false
		case *syntax.Redirect:
			ok = ok && sc.namesOnlyCopiedFiles(n)
		case *syntax.CallExpr:
			ok = ok && len(n.Args) > 0 && sc.namesOnlyCopiedFiles(n)
			for _, args := range sc.readings(n) {
				name := path.Base(args[0])
				ok = ok && !slices.Contains(changesShell, name) && !slices.Contains(leavesShell, name)
			}
		}
		return ok
	})
	return ok
}

func (sc *scan) namesOnlyCopiedFiles(n syntax.Node) bool {
	ok := true
	syntax.Walk(n, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.CallExpr:
			for _, args := range sc.readings(n) {
				ok = ok && !slices.ContainsFunc(args[1:], sc.namesFileOnlyHere)
			}
		case *syntax.Redirect:
			if n.Word != nil && n.Hdoc == nil {
				ok = ok && !slices.ContainsFunc(sc.texts(n.Word), sc.namesFileOnlyHere)
			}
		}
		return ok
	})
	return ok
}

func (sc *scan) namesFileOnlyHere(arg string) bool {
	if _, value, found := strings.Cut(arg, "="); found {
		arg = value
	}
	switch {
	case strings.HasPrefix(arg, "~"):
		return true
	case strings.HasPrefix(arg, "/"), strings.HasPrefix(arg, "../"):
		return !sc.isCopied(arg)
	}
	return false
}

func endOf(stmt *syntax.Stmt) int {
	if stmt.Semicolon.IsValid() {
		return int(stmt.Semicolon.Offset())
	}
	return int(stmt.End().Offset())
}

func holdsHeredoc(file *syntax.File, start, end int) bool {
	found := false
	syntax.Walk(file, func(n syntax.Node) bool {
		if r, ok := n.(*syntax.Redirect); ok && (r.Op == syntax.Hdoc || r.Op == syntax.DashHdoc) {
			operator := int(r.OpPos.Offset())
			body := operator
			if r.Hdoc != nil {
				body = int(r.Hdoc.Pos().Offset())
			}
			found = found || operator >= start && operator < end || body >= start && body < end
		}
		return !found
	})
	return found
}
