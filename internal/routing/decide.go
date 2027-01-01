package routing

import (
	"fmt"
	"path"
	"slices"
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
	Pieces  Pieces `json:"-"`
}

type Place struct {
	Dir      string
	Folders  []string
	Machines []string
	Read     func(path string) (string, bool)
	Copied   func(path string) bool
	Outside  func(folder string) bool

	OnlyWholeCalls bool
}

func newScan(s settings.Settings, at Place) scan {
	return scan{settings: s, place: at, shell: shell{dir: at.Dir, variables: map[string][]string{}}, written: map[string]string{}, seen: map[string]bool{}}
}

func foldersOf(command, dir string) []string {
	sc := newScan(settings.Settings{}, Place{Dir: dir})
	sc.text(command, 0)
	return sc.worksIn
}

func Decide(command string, s settings.Settings, at Place) Decision {
	file, err := parse(command)
	if err != nil {
		return Decision{Action: KeepLocal}
	}
	sc := newScan(s, at)
	sc.file(file, command, 0)
	if sc.viaIBX {
		return Decision{Action: KeepLocal}
	}
	unasked := sc.decision()
	if unasked.Action == Send {
		unasked.Pieces = Pieces{Sent: command}
	}
	if sc.heavy != "" && sc.local != "" {
		withoutLocal := sc
		withoutLocal.local = ""
		if pieces, ok := sc.split(file, command); ok && withoutLocal.decision().Action == Send {
			unasked = Decision{Action: Send, Pieces: pieces}
		}
	}
	value, given := keepLocalValue(file)
	if !given {
		return unasked
	}
	reason, ok := meaningful(value)
	switch {
	case ok && unasked.Action == Send && blamesUnreachableMachine(reason, at.Machines):
		return Decision{Action: Refuse, Message: unreachableRefusal}
	case ok && unasked.Action == Send && onlyRepeatsAnInstruction(reason):
		return Decision{Action: Refuse, Message: instructionRefusal}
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
	case sc.heavy != "" && sc.place.Outside != nil && slices.ContainsFunc(sc.heavyIn, sc.place.Outside):
		folder := sc.heavyIn[slices.IndexFunc(sc.heavyIn, sc.place.Outside)]
		return Decision{
			Action:  KeepLocalWithAdvice,
			Reason:  fmt.Sprintf("`%s` runs in `%s`, outside any Checkout", sc.heavy, folder),
			Message: fmt.Sprintf("This command ran on this computer, not through ibx. `%s` runs in `%s`, and ibx found no single Checkout there to copy.", sc.heavy, folder),
		}
	case sc.heavy != "" && sc.worksSomewhere:
		return Decision{
			Action:  KeepLocalWithAdvice,
			Reason:  "ibx can't tell which folder the command works in",
			Message: fmt.Sprintf("This command ran on this computer, not through ibx. It changes to a folder that ibx can't work out from the text, so ibx doesn't know which Checkout to copy. Write the folder's full path after `cd`, and the command with `%s` goes to a Machine through ibx.", sc.heavy),
		}
	case sc.heavy != "" && len(sc.place.Folders) > 1:
		folders := "`" + strings.Join(sc.place.Folders, "` and `") + "`"
		return Decision{
			Action:  KeepLocalWithAdvice,
			Reason:  "the command works in " + folders,
			Message: fmt.Sprintf("This command ran on this computer, not through ibx. It works in %s, and ibx copies one Checkout for each command. Give each folder a command of its own that starts with `cd` and the folder's full path: the one with `%s` then goes to a Machine through ibx.", folders, sc.heavy),
		}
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
	texts := new(scan).texts(w)
	if len(texts) == 0 {
		return "", false
	}
	return texts[0], true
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
