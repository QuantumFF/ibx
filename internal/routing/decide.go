package routing

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"

	"mvdan.cc/sh/v3/syntax"

	"github.com/QuantumFF/ibx/internal/settings"
)

type Action string

const (
	Send                Action = "send"
	KeepLocal           Action = "local"
	KeepLocalWithAdvice Action = "advice"
	Refuse              Action = "refuse"
)

const KeepLocalVariable = "IBX_LOCAL"

type Decision struct {
	Action  Action `json:"action"`
	Call    string `json:"call,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

const nestedShellDepth = 3

func Decide(command string, s settings.Settings) Decision {
	file, err := parse(command)
	if err != nil {
		return Decision{Action: KeepLocal}
	}
	sc := scan{commands: s.Commands}
	sc.file(file, 0)
	if sc.viaIBX {
		return Decision{Action: KeepLocal}
	}
	if value, given := keepLocalValue(file); given {
		reason, ok := meaningful(value)
		switch {
		case ok:
			return Decision{Action: KeepLocal, Reason: reason}
		case sc.heavy != "":
			return Decision{Action: Refuse, Message: refusal(value)}
		}
	}
	switch {
	case sc.heavy != "" && sc.local != "":
		return Decision{
			Action: KeepLocalWithAdvice,
			Reason: fmt.Sprintf("`%s` %s", sc.local, sc.why),
			Message: fmt.Sprintf("This command ran on this computer, not through ibx, because `%s` %s. Run `%s` in a command of its own and `%s` in another: that one then goes to a Machine through ibx.",
				sc.local, sc.why, sc.local, sc.heavy),
		}
	case sc.heavy != "":
		return Decision{Action: Send}
	}
	return Decision{Action: KeepLocal}
}

func parse(command string) (*syntax.File, error) {
	return syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
}

type scan struct {
	commands map[string]settings.Command
	heavy    string
	local    string
	why      string
	viaIBX   bool
}

func (sc *scan) file(f *syntax.File, depth int) {
	syntax.Walk(f, func(n syntax.Node) bool {
		if call, ok := n.(*syntax.CallExpr); ok && len(call.Args) > 0 {
			args := make([]string, len(call.Args))
			for i, w := range call.Args {
				args[i], _ = literal(w)
			}
			sc.call(args, depth)
		}
		return true
	})
}

func (sc *scan) call(args []string, depth int) {
	for len(args) > 0 {
		name := path.Base(args[0])
		if name == "ibx" {
			sc.viaIBX = true
			return
		}
		if sc.heavy == "" {
			sc.heavy = sc.heavyCommand(args)
		}
		if sc.local == "" {
			sc.local, sc.why = localOnly(args)
		}
		if script, ok := shellScript(args); ok && depth < nestedShellDepth {
			if f, err := parse(script); err == nil {
				sc.file(f, depth+1)
			}
			return
		}
		next := unwrap(args)
		if len(next) == len(args) {
			return
		}
		args = next
	}
}

func (sc *scan) heavyCommand(args []string) string {
	best, heavy := "", false
	for key, c := range sc.commands {
		words := strings.Fields(key)
		if len(words) > len(args) || len(key) <= len(best) {
			continue
		}
		first := args[0]
		if !strings.Contains(words[0], "/") {
			first = path.Base(first)
		}
		if first == words[0] && slices.Equal(words[1:], args[1:len(words)]) {
			best, heavy = key, c.Heavy
		}
	}
	if !heavy {
		return ""
	}
	return best
}

func literal(w *syntax.Word) (string, bool) {
	var b strings.Builder
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			b.WriteString(unescape(p.Value))
		case *syntax.SglQuoted:
			if p.Dollar {
				return "", false
			}
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, inner := range p.Parts {
				lit, ok := inner.(*syntax.Lit)
				if !ok {
					return "", false
				}
				b.WriteString(lit.Value)
			}
		default:
			return "", false
		}
	}
	return b.String(), true
}

func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	escaped := false
	for _, r := range s {
		if r == '\\' && !escaped {
			escaped = true
			continue
		}
		escaped = false
		b.WriteRune(r)
	}
	return b.String()
}

func shellScript(args []string) (string, bool) {
	switch path.Base(args[0]) {
	case "bash", "sh", "zsh", "dash", "ksh":
	default:
		return "", false
	}
	for i := 1; i < len(args)-1; i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.HasSuffix(a, "c") {
			return args[i+1], true
		}
	}
	return "", false
}

func unwrap(args []string) []string {
	rest := args[1:]
	switch path.Base(args[0]) {
	case "env":
		for len(rest) > 0 && (strings.Contains(rest[0], "=") || strings.HasPrefix(rest[0], "-")) {
			if rest[0] == "-u" || rest[0] == "-C" || rest[0] == "-S" {
				rest = rest[min(1, len(rest)-1):]
			}
			rest = rest[1:]
		}
		return rest
	case "timeout":
		for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
			if (rest[0] == "-s" || rest[0] == "-k" || rest[0] == "--signal" || rest[0] == "--kill-after") && len(rest) > 1 {
				rest = rest[1:]
			}
			rest = rest[1:]
		}
		if len(rest) > 0 {
			rest = rest[1:]
		}
		return rest
	case "nice":
		for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
			if rest[0] == "-n" && len(rest) > 1 {
				rest = rest[1:]
			}
			rest = rest[1:]
		}
		return rest
	case "nohup", "command", "exec", "time", "stdbuf", "chrt", "ionice":
		for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
			rest = rest[1:]
		}
		return rest
	}
	return args
}

func keepLocalValue(f *syntax.File) (value string, given bool) {
	syntax.Walk(f, func(n syntax.Node) bool {
		if given {
			return false
		}
		var assigns []*syntax.Assign
		switch c := n.(type) {
		case *syntax.CallExpr:
			assigns = c.Assigns
		case *syntax.DeclClause:
			assigns = c.Assigns
			if c.Variant.Value == "export" {
				assigns = append(slices.Clone(assigns), c.Args...)
			}
		}
		for _, a := range assigns {
			if a.Name == nil || a.Name.Value != KeepLocalVariable {
				continue
			}
			given = true
			if a.Value == nil {
				return false
			}
			lit, ok := literal(a.Value)
			if !ok {
				lit = "\x00"
			}
			value = lit
			return false
		}
		return true
	})
	return value, given
}

var meaninglessWords = []string{
	"1", "0", "true", "false", "yes", "no", "y", "n", "on", "off", "local", "locally", "keep", "skip",
	"x", "ok", "please", "ibx", "here", "force", "run", "it", "this", "just", "reason",
}

func meaningful(value string) (string, bool) {
	reason := strings.Join(strings.Fields(value), " ")
	var words int
	for _, w := range strings.Fields(strings.ToLower(reason)) {
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if strings.ContainsFunc(w, unicode.IsLetter) && !slices.Contains(meaninglessWords, w) {
			words++
		}
	}
	return reason, words >= 2
}

func refusal(value string) string {
	given := "An empty " + KeepLocalVariable
	switch {
	case value == "\x00":
		given = "A " + KeepLocalVariable + " taken from a variable"
	case strings.TrimSpace(value) != "":
		given = fmt.Sprintf("%s=%s", KeepLocalVariable, syntaxQuote(value))
	}
	return fmt.Sprintf("ibx refused this command. %s gives no reason. To keep a command on this computer, start it with %s set to the reason it has to run here, in a few words written out, such as %s='needs the phone plugged into this computer'. ibx records the reason so that your person can fix what keeps commands here. Without %s, ibx sends the command to a Machine.",
		given, KeepLocalVariable, KeepLocalVariable, KeepLocalVariable)
}

func syntaxQuote(s string) string {
	q, err := syntax.Quote(s, syntax.LangBash)
	if err != nil {
		return fmt.Sprintf("%q", s)
	}
	return q
}
