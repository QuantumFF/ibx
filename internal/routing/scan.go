package routing

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/QuantumFF/ibx/internal/commandline"
	"github.com/QuantumFF/ibx/internal/settings"
)

const nestedShellDepth = 3

type scan struct {
	settings settings.Settings
	place    Place
	dir      string
	moves    int
	written  map[string]string
	seen     map[string]bool
	heavy    string
	local    string
	why      string
	onDisk   heavyScript
	viaIBX   bool
}

type heavyScript struct {
	name  string
	file  string
	heavy string
}

func (sc *scan) file(f *syntax.File, text string, depth int) {
	type visit struct {
		node syntax.Node
		dir  string
	}
	var open []visit
	syntax.Walk(f, func(n syntax.Node) bool {
		if n == nil {
			left := open[len(open)-1]
			open = open[:len(open)-1]
			switch left.node.(type) {
			case *syntax.Subshell, *syntax.CmdSubst, *syntax.ProcSubst:
				sc.dir = left.dir
			}
			return true
		}
		open = append(open, visit{n, sc.dir})
		switch n := n.(type) {
		case *syntax.Stmt:
			sc.writes(n, text, depth)
		case *syntax.CallExpr:
			if len(n.Args) > 0 {
				sc.call(literals(n), depth)
			}
		}
		return true
	})
}

func literals(call *syntax.CallExpr) []string {
	args := make([]string, len(call.Args))
	for i, w := range call.Args {
		args[i], _ = literal(w)
	}
	return args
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
	if found && c.Heavy && sc.heavy == "" {
		sc.heavy = key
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
			return
		}
		args = next
	}
}

func (sc *scan) move(args []string) {
	if len(args) == 2 && args[0] == "cd" && args[1] != "" && args[1] != "-" && !strings.HasPrefix(args[1], "~") {
		sc.dir = sc.resolve(args[1])
		return
	}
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
	dir := sc.dir
	run()
	sc.dir = dir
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
	inside := scan{settings: sc.settings, place: sc.place, dir: sc.dir, written: map[string]string{}, seen: sc.seen}
	inside.text(text, depth+1)
	heavy := cmp.Or(inside.heavy, inside.onDisk.heavy)
	if heavy != "" && !inside.viaIBX && sc.onDisk.heavy == "" {
		sc.onDisk = heavyScript{name: name, file: file, heavy: heavy}
	}
}

func (sc *scan) writes(stmt *syntax.Stmt, source string, depth int) {
	input, given := standardInput(stmt, source)
	var text string
	var replaced, extended []string
	if call, ok := stmt.Cmd.(*syntax.CallExpr); ok {
		for _, args := range commandline.Forms(literals(call)) {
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
		target, plain := literal(r.Word)
		switch {
		case !plain:
		case r.Op == syntax.RdrOut || r.Op == syntax.RdrClob:
			replaced = append(replaced, target)
		case r.Op == syntax.AppOut:
			extended = append(extended, target)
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
	file := sc.resolve(target)
	sc.written[file] = text
	delete(sc.seen, file)
}

func readsStandardInput(args []string) bool {
	_, inline := commandline.ShellScript(args)
	return commandline.IsShell(args) && !inline && commandline.ScriptFile(args) == ""
}

var expandedHeredoc = strings.NewReplacer(`\\`, `\`, `\$`, `$`, "\\`", "`", "\\\n", "")

func standardInput(stmt *syntax.Stmt, source string) (text string, given bool) {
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
			text, given = literal(r.Word)
		}
	}
	return text, given
}
