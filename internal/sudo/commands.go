package sudo

import (
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

func Commands(script string) []string {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(script), "")
	if err != nil {
		return nil
	}
	var commands []string
	syntax.Walk(file, func(node syntax.Node) bool {
		stmt, ok := node.(*syntax.Stmt)
		if !ok {
			return true
		}
		if call, ok := stmt.Cmd.(*syntax.CallExpr); ok && len(call.Args) > 0 && call.Args[0].Lit() == "sudo" {
			end := stmt.End().Offset()
			for _, r := range stmt.Redirs {
				if r.Hdoc != nil {
					end = max(end, r.Hdoc.End().Offset())
				}
			}
			text := strings.TrimRight(script[stmt.Pos().Offset():end], "; \t")
			if !slices.Contains(commands, text) {
				commands = append(commands, text)
			}
		}
		return true
	})
	return commands
}
