package commandline

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

var (
	interpreter = regexp.MustCompile(`^(node|bun|deno|ruby|perl|php|python[0-9.]*)$`)
	javaClass   = regexp.MustCompile(`^(?:[a-z_][A-Za-z0-9_]*\.)+([A-Z][A-Za-z0-9_$]*)$`)
	unquoted    = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)
	shells      = []string{"sh", "bash", "zsh", "dash", "ksh"}
)

func FromArgs(args []string) string {
	if len(args) == 1 {
		args = strings.Fields(args[0])
	}
	if len(args) == 0 {
		return ""
	}
	if interpreter.MatchString(path.Base(args[0])) && len(args) > 1 && installed(args[1]) {
		args = args[1:]
	}
	name := path.Base(args[0])
	if name == "java" {
		for _, arg := range args[1:] {
			if class := javaClass.FindStringSubmatch(arg); class != nil {
				return name + " " + class[1]
			}
		}
	}
	for _, ending := range []string{".js", ".cjs", ".mjs"} {
		name = strings.TrimSuffix(name, ending)
	}
	words := []string{name}
	for _, arg := range args[1:] {
		if quoted, err := syntax.Quote(arg, syntax.LangBash); err == nil && !unquoted.MatchString(arg) {
			arg = quoted
		}
		words = append(words, arg)
	}
	return strings.Join(words, " ")
}

func installed(script string) bool {
	return path.IsAbs(script) || strings.Contains(script, "node_modules/")
}

func IsShell(args []string) bool {
	return len(args) > 0 && slices.Contains(shells, path.Base(args[0]))
}

func ShellScript(args []string) (string, bool) {
	if !IsShell(args) {
		return "", false
	}
	for i, arg := range args[:len(args)-1] {
		if i > 0 && strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.HasSuffix(arg, "c") {
			return args[i+1], true
		}
	}
	return "", false
}

func ScriptFile(args []string) string {
	if len(args) == 0 {
		return ""
	}
	if sources(args) {
		return first(args[1:])
	}
	return first(scriptCall(args))
}

func sources(args []string) bool {
	return args[0] == "source" || args[0] == "."
}

func scriptCall(args []string) []string {
	if !IsShell(args) {
		return nil
	}
	if _, inline := ShellScript(args); inline {
		return nil
	}
	rest := args[1:]
	for len(rest) > 0 && rest[0] != "" && (rest[0][0] == '-' || rest[0][0] == '+') {
		option := rest[0]
		rest = rest[1:]
		if option == "--" || option == "-" {
			break
		}
		short := !strings.HasPrefix(option, "--")
		if short && strings.ContainsAny(option, "ns") {
			return nil
		}
		takesValue := short && strings.ContainsAny(option, "oO") || option == "--rcfile" || option == "--init-file"
		if takesValue && len(rest) > 0 {
			rest = rest[1:]
		}
	}
	return rest
}

func first(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

func RunsInShell(script string) bool {
	shebang, found := strings.CutPrefix(script, "#!")
	if !found {
		return !strings.Contains(script, "\x00")
	}
	line, _, _ := strings.Cut(shebang, "\n")
	return slices.ContainsFunc(strings.Fields(line), func(word string) bool { return IsShell([]string{word}) })
}
