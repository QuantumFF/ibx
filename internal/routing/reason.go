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

var (
	computerWords = []string{"machine", "machines", "host", "hosts", "runner", "runners", "remote", "remotes", "offload", "pool", "network", "connection", "ssh"}
	unreachable   = regexp.MustCompile(`\b(?:unreachable|unavailable|offline|asleep|dropping|(?:is|are) down|(?:not|isn't|aren't) (?:reachable|available|online)|(?:can't|cannot|can not) (?:be )?reach(?:ed)?)\b( (?:from|on|in|inside|to|for)\b)?`)
	noneReachable = regexp.MustCompile(`\bno (?:\w+ ){0,2}(?:machines?|hosts?|runners?) (?:is |are )?(?:available|reachable|online)\b`)
)

func blamesUnreachableMachine(reason string, machines []string) bool {
	reason = strings.ToLower(reason)
	if noneReachable.MatchString(reason) {
		return true
	}
	namesComputer := slices.ContainsFunc(strings.FieldsFunc(reason, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '.'
	}), func(word string) bool {
		return slices.Contains(computerWords, word) || slices.ContainsFunc(machines, func(m string) bool { return strings.EqualFold(m, word) })
	})
	return namesComputer && slices.ContainsFunc(unreachable.FindAllStringSubmatch(reason, -1), func(m []string) bool { return m[1] == "" })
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
