package routing

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/QuantumFF/ibx/internal/commandline"
	"github.com/QuantumFF/ibx/internal/settings"
)

const nestedShellDepth = 3

type scan struct {
	shell
	settings       settings.Settings
	place          Place
	moves          int
	written        map[string]string
	seen           map[string]bool
	heavy          string
	heavyIn        []string
	worksIn        []string
	worksSomewhere bool
	local          string
	why            string
	onDisk         heavyScript
	viaIBX         bool
}

type shell struct {
	dir       string
	previous  string
	lost      bool
	variables map[string][]string
}

func (s shell) copied() shell {
	s.variables = maps.Clone(s.variables)
	return s
}

type heavyScript struct {
	name  string
	file  string
	heavy string
}

func (sc *scan) file(f *syntax.File, text string, depth int) {
	type visit struct {
		node  syntax.Node
		shell shell
	}
	var open []visit
	ownShell := map[syntax.Node]bool{}
	syntax.Walk(f, func(n syntax.Node) bool {
		if n == nil {
			left := open[len(open)-1]
			open = open[:len(open)-1]
			lostInside := sc.lost
			if ownShell[left.node] {
				sc.shell = left.shell
			}
			switch n := left.node.(type) {
			case *syntax.FuncDecl:
				sc.lost = sc.lost || lostInside
			case *syntax.CallExpr:
				if len(n.Args) == 0 {
					sc.assign(n.Assigns)
				}
			case *syntax.DeclClause:
				sc.assign(n.Args)
			}
			return true
		}
		open = append(open, visit{n, sc.shell})
		switch n := n.(type) {
		case *syntax.Stmt:
			ownShell[n] = ownShell[n] || n.Background
		case *syntax.Subshell, *syntax.CmdSubst, *syntax.ProcSubst, *syntax.FuncDecl:
			ownShell[n] = true
		case *syntax.BinaryCmd:
			if n.Op == syntax.Pipe || n.Op == syntax.PipeAll {
				ownShell[n.X], ownShell[n.Y] = true, true
			}
		}
		if ownShell[n] {
			sc.shell = sc.copied()
		}
		switch n := n.(type) {
		case *syntax.Stmt:
			sc.writes(n, text, depth)
		case *syntax.ForClause:
			sc.loopOver(n.Loop)
		case *syntax.CallExpr:
			sc.calls(sc.readings(n), depth)
		}
		return true
	})
}

func (sc *scan) calls(readings [][]string, depth int) {
	if len(readings) == 0 {
		return
	}
	before, after := sc.shell, sc.shell
	lost := false
	for _, args := range readings {
		sc.dir, sc.previous, sc.lost = before.dir, before.previous, before.lost
		sc.call(args, depth)
		sc.forget(args)
		lost = lost || sc.lost
		if sc.dir != before.dir {
			after = sc.shell
		}
	}
	sc.dir, sc.previous, sc.lost = after.dir, after.previous, lost
	if len(readings) > 1 && after.dir != before.dir {
		sc.leave()
	}
}

func (sc *scan) text(script string, depth int) {
	if depth > nestedShellDepth {
		return
	}
	if f, err := parse(script); err == nil {
		sc.file(f, script, depth)
	}
}

func (sc *scan) call(args []string, depth int) {
	key, c, found := sc.settings.Match(args)
	if found && c.Heavy {
		sc.heavy = cmp.Or(sc.heavy, key)
		sc.heavyIn = append(sc.heavyIn, sc.dir)
	}
	for len(args) > 0 {
		name := path.Base(args[0])
		if name == "ibx" {
			sc.viaIBX = true
			return
		}
		if name == "cd" || name == "pushd" || name == "popd" {
			sc.move(args)
			return
		}
		if sc.local == "" {
			sc.local, sc.why = localOnly(args)
		}
		if script, ok := commandline.ShellScript(args); ok {
			sc.inChild(func() { sc.text(script, depth+1) })
			return
		}
		if !found && sc.scanScript(args, depth) {
			return
		}
		next := commandline.Next(args)
		if slices.Equal(next, args) {
			if !slices.Contains(sameInEveryFolder, name) && !readsStandardInput(args) {
				sc.works()
			}
			return
		}
		args = next
	}
}

var sameInEveryFolder = []string{
	"set", "shopt", "unset", "trap", "wait", "exit", "ulimit", "umask", "true", "false", ":",
	"echo", "printf", "sleep", "date",
}

func (sc *scan) works() {
	sc.worksSomewhere = sc.worksSomewhere || sc.lost
	if path.IsAbs(sc.dir) && !slices.Contains(sc.worksIn, sc.dir) {
		sc.worksIn = append(sc.worksIn, sc.dir)
	}
}

func (sc *scan) move(args []string) {
	from := sc.dir
	switch {
	case len(args) == 2 && args[0] == "cd" && args[1] == "-" && path.IsAbs(sc.previous):
		sc.dir, sc.lost = sc.previous, false
		sc.works()
	case len(args) == 2 && args[0] != "popd" && args[1] != "" && !strings.ContainsAny(args[1][:1], "-+~"):
		if path.IsAbs(args[1]) {
			sc.lost = false
		} else {
			sc.works()
		}
		sc.dir = sc.resolve(args[1])
		sc.works()
	default:
		sc.leave()
		sc.lost = true
	}
	sc.previous = from
}

func (sc *scan) leave() {
	sc.moves++
	sc.dir = fmt.Sprintf("unknown-%d", sc.moves)
}

func (sc *scan) resolve(name string) string {
	if path.IsAbs(name) {
		return path.Clean(name)
	}
	return path.Join(sc.dir, name)
}

func (sc *scan) inChild(run func()) {
	outer := sc.shell
	sc.variables = map[string][]string{}
	run()
	sc.shell = outer
}

func (sc *scan) scanScript(args []string, depth int) bool {
	name := commandline.ScriptFile(args)
	direct := name == "" && strings.Contains(args[0], "/")
	if direct {
		name = args[0]
	}
	if name == "" {
		return false
	}
	file := sc.resolve(name)
	text, written := sc.written[file]
	if written && !path.IsAbs(name) {
		sc.works()
	}
	if !written {
		sc.scanOnDisk(name, file, depth)
		return false
	}
	if direct && !commandline.RunsInShell(text) {
		return false
	}
	if sc.seen[file] {
		return true
	}
	sc.seen[file] = true
	if direct || commandline.IsShell(args) {
		sc.inChild(func() { sc.text(text, depth+1) })
	} else {
		sc.text(text, depth+1)
	}
	return true
}

func (sc *scan) scanOnDisk(name, file string, depth int) {
	if sc.seen[file] || !path.IsAbs(file) || sc.place.Read == nil {
		return
	}
	sc.seen[file] = true
	text, found := sc.place.Read(file)
	if !found || !commandline.RunsInShell(text) {
		return
	}
	inside := newScan(sc.settings, sc.place)
	inside.dir, inside.seen = sc.dir, sc.seen
	inside.text(text, depth+1)
	heavy := cmp.Or(inside.heavy, inside.onDisk.heavy)
	if heavy != "" && !inside.viaIBX && sc.onDisk.heavy == "" {
		sc.onDisk = heavyScript{name: name, file: file, heavy: heavy}
	}
}

func (sc *scan) writes(stmt *syntax.Stmt, source string, depth int) {
	input, given := sc.standardInput(stmt, source)
	var text string
	var replaced, extended []string
	if call, ok := stmt.Cmd.(*syntax.CallExpr); ok {
		var forms [][]string
		for _, args := range sc.readings(call) {
			forms = append(forms, commandline.Forms(args)...)
		}
		for _, args := range forms {
			switch path.Base(args[0]) {
			case "cat":
				text = input
			case "echo":
				text = strings.Join(args[1:], " ")
			case "printf":
				text = strings.ReplaceAll(strings.Join(args[1:], "\n"), `\n`, "\n")
			case "tee":
				text = input
				if slices.Contains(args, "-a") || slices.Contains(args, "--append") {
					extended = append(extended, args[1:]...)
				} else {
					replaced = append(replaced, args[1:]...)
				}
			default:
				if given && readsStandardInput(args) {
					sc.inChild(func() { sc.text(input, depth+1) })
				}
			}
		}
	}
	for _, r := range stmt.Redirs {
		switch r.Op {
		case syntax.RdrOut, syntax.RdrClob:
			replaced = append(replaced, sc.texts(r.Word)...)
		case syntax.AppOut:
			extended = append(extended, sc.texts(r.Word)...)
		}
	}
	for _, target := range replaced {
		sc.record(target, text)
	}
	for _, target := range extended {
		if earlier := sc.written[sc.resolve(target)]; earlier != "" || text != "" {
			sc.record(target, earlier+"\n"+text)
		}
	}
}

func (sc *scan) record(target, text string) {
	if !path.IsAbs(target) {
		sc.works()
	}
	file := sc.resolve(target)
	sc.written[file] = text
	delete(sc.seen, file)
}

func readsStandardInput(args []string) bool {
	_, inline := commandline.ShellScript(args)
	return commandline.IsShell(args) && !inline && commandline.ScriptFile(args) == ""
}

var expandedHeredoc = strings.NewReplacer(`\\`, `\`, `\$`, `$`, "\\`", "`", "\\\n", "")

func (sc *scan) standardInput(stmt *syntax.Stmt, source string) (text string, given bool) {
	for _, r := range stmt.Redirs {
		switch r.Op {
		case syntax.Hdoc, syntax.DashHdoc:
			if r.Hdoc == nil {
				continue
			}
			text, given = source[r.Hdoc.Pos().Offset():r.Hdoc.End().Offset()], true
			if _, unquoted := r.Word.Parts[0].(*syntax.Lit); unquoted {
				text = expandedHeredoc.Replace(text)
			}
		case syntax.WordHdoc:
			if texts := sc.texts(r.Word); len(texts) > 0 {
				text, given = texts[0], true
			}
		}
	}
	return text, given
}
