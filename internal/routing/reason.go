package routing

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"mvdan.cc/sh/v3/syntax"
)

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

const unreachableRefusal = "ibx refused this command. An unreachable Machine is no reason to keep it on this computer: ibx asks every Machine again for each command, and runs this one here by itself when no other Machine is reachable. Send it again without " + KeepLocalVariable + ". If something else keeps it on this computer, give that as the reason."

const (
	otherComputers = `machines?|hosts?|runners?|remotes?|laptops?|desktops?`
	linking        = `(?:is|are|was|were|went|has been|have been|keeps?|appears?|currently|temporarily|now|still|all|both|again|seems?|be)`
	away           = `(?:unreachable|unavailable|offline|asleep|dropping|down|(?:can't|cannot|can not) be reached|(?:not|isn't|aren't) (?:currently )?(?:reachable|available|online))`
	which          = `(?:(?:the|other|another|any|all|ibx) )*`
)

func blamesUnreachableMachine(reason string, machines []string) bool {
	computer := otherComputers
	for _, m := range machines {
		computer += "|" + regexp.QuoteMeta(strings.ToLower(m))
	}
	computer = "(?:" + computer + ")"
	reason = strings.ToLower(reason)
	for _, pattern := range []string{
		`\bno (?:\w+ ){0,2}` + computer + ` (?:is |are )?(?:available|reachable|online)\b`,
		`\b(?:can't|cannot|can not) reach ` + which + `(?:remote )?` + computer + `\b`,
	} {
		if regexp.MustCompile(pattern).MatchString(reason) {
			return true
		}
	}
	otherSubject := `(this |(?:when|if) (?:(?:the|a|any|every|each) )?)?`
	outOfReachThere := `( (?:from|by|on|to|for) ` + which + computer + `\b| elsewhere\b)?`
	computerIsAway := regexp.MustCompile(`(?:^|[^\w.-])` + otherSubject + computer + `[:)]?(?: ` + linking + `)* ` + away + `\b` + outOfReachThere)
	for _, match := range computerIsAway.FindAllStringSubmatch(reason, -1) {
		if match[1] == "" && match[2] == "" {
			return true
		}
	}
	return false
}

const instructionRefusal = "ibx refused this command. An instruction to run it on this computer is no reason by itself: ibx copies the Checkout with its uncommitted changes to a Machine, runs the command there and brings the changed files back. Send it again without " + KeepLocalVariable + ". If the command needs something that only this computer has, give that as the reason. If your person asked for it to run here, say that."

var (
	instructors  = []string{"task", "brief", "ticket", "issue", "spec", "plan", "prompt", "instruction", "instructions", "coordinator", "orchestrator", "lead", "parent", "agent", "skill"}
	instructing  = []string{"says", "said", "say", "asks", "asked", "ask", "requires", "required", "require", "wants", "wanted", "tells", "told", "instructs", "instructed", "per"}
	instructed   = []string{"told", "instructed"}
	ofRunning    = []string{"run", "runs", "running", "stay", "keep", "work", "worked", "be", "command", "commands", "test", "tests", "check", "checks", "suite", "merge", "everything", "it", "them", "use", "must", "should", "do", "don't"}
	onlyHere     = []string{"here", "local", "locally", "machine", "computer", "laptop"}
	linkingWords = []string{"the", "this", "that", "my", "its", "all", "whole", "every", "a", "i", "was", "of", "for", "to", "on", "and", "by", "in", "as", "main", "so", "only", "not", "never", "any", "another", "other", "remote", "through", "with", "ibx"}
)

func onlyRepeatsAnInstruction(reason string) bool {
	words := strings.FieldsFunc(strings.ToLower(reason), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' })
	if slices.ContainsFunc(words, func(w string) bool {
		return !slices.Contains(slices.Concat(instructors, instructing, ofRunning, onlyHere, linkingWords), w)
	}) {
		return false
	}
	says := func(options []string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return slices.Contains(options, w) })
	}
	quotesOne := says(instructors) && (says(instructing) || strings.Contains(reason, ":"))
	return says(onlyHere) && (quotesOne || says(instructed))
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
