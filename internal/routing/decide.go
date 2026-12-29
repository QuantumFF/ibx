package routing

import (
	"fmt"
	"path"
	"strings"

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

const keptLocalMessage = KeepLocalVariable + " kept only this command on this computer: leave it out of the next one unless that one has to run here too, and an unreachable Machine is no reason, since ibx asks the Pool again and runs the command here by itself when nothing else is reachable."

type Decision struct {
	Action  Action `json:"action"`
	Call    string `json:"call,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

type Place struct {
	Dir      string
	Machines []string
	Read     func(path string) (string, bool)
	Copied   func(path string) bool
}

func Decide(command string, s settings.Settings, at Place) Decision {
	file, err := parse(command)
	if err != nil {
		return Decision{Action: KeepLocal}
	}
	sc := scan{settings: s, place: at, dir: at.Dir, written: map[string]string{}, seen: map[string]bool{}}
	sc.file(file, command, 0)
	if sc.viaIBX {
		return Decision{Action: KeepLocal}
	}
	unasked := sc.decision()
	value, given := keepLocalValue(file)
	if !given {
		return unasked
	}
	reason, ok := meaningful(value)
	switch {
	case ok && unasked.Action == Send && blamesUnreachableMachine(reason, at.Machines):
		return Decision{Action: Refuse, Message: unreachableRefusal}
	case ok && sc.heavy != "":
		return Decision{Action: KeepLocal, Reason: reason, Message: keptLocalMessage}
	case ok:
		return Decision{Action: KeepLocal, Reason: reason}
	case sc.heavy != "":
		return Decision{Action: Refuse, Message: refusal(value)}
	}
	return unasked
}

func (sc *scan) decision() Decision {
	switch {
	case sc.heavy != "" && sc.local != "":
		return Decision{
			Action: KeepLocalWithAdvice,
			Reason: fmt.Sprintf("`%s` %s", sc.local, sc.why),
			Message: fmt.Sprintf("This command ran on this computer, not through ibx, because `%s` %s. Run `%s` in a command of its own and `%s` in another: that one then goes to a Machine through ibx.",
				sc.local, sc.why, sc.local, sc.heavy),
		}
	case sc.onDisk.heavy != "" && !sc.place.Copied(sc.onDisk.file):
		return keptScript(sc.onDisk, "ibx doesn't copy that script to Machines: it is outside this Checkout, or git ignores it. If it can run on a Machine, write its text in the command that runs it, and ibx sends that command.")
	case sc.onDisk.heavy != "" && sc.heavy == "":
		return keptScript(sc.onDisk, fmt.Sprintf("ibx can't tell whether the script also needs something on this computer. If it can run on a Machine, give `%s` heavy = true under [commands] in ibx.toml, or write its text in the command that runs it. heavy = false keeps it here without this message.", path.Clean(sc.onDisk.name)))
	case sc.heavy != "":
		return Decision{Action: Send}
	}
	return Decision{Action: KeepLocal}
}

func keptScript(script heavyScript, why string) Decision {
	return Decision{
		Action:  KeepLocalWithAdvice,
		Reason:  fmt.Sprintf("the script `%s` runs `%s`", script.name, script.heavy),
		Message: fmt.Sprintf("This command ran on this computer, not through ibx. `%s` runs `%s`, and %s", script.name, script.heavy, why),
	}
}

func parse(command string) (*syntax.File, error) {
	return syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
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
