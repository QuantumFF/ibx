package settings_test

import (
	"testing"

	"github.com/QuantumFF/ibx/internal/settings"
)

func TestACommandIsRepeatableWhenItStartsWithARepeatableCommand(t *testing.T) {
	s := settings.Settings{Commands: map[string]settings.Command{
		"pnpm test":       {Repeatable: true},
		"pnpm test e2e":   {Repeatable: false},
		"cargo build":     {Heavy: true},
		"./scripts/check": {Repeatable: true},
	}}
	for command, want := range map[string]bool{
		"pnpm test":                 true,
		"  pnpm   test  ":           true,
		"pnpm test --filter shop":   true,
		"pnpm testing":              false,
		"pnpm test e2e":             false,
		"pnpm test e2e --headed":    false,
		"cargo build":               false,
		"./scripts/check --fix":     true,
		"pnpm":                      false,
		"pnpm test && rm -rf dist":  false,
		"pnpm test; deploy":         false,
		"pnpm test | tee out.txt":   false,
		"pnpm test > out.txt":       false,
		"pnpm test $(cat args)":     false,
		"pnpm test `cat args`":      false,
		"pnpm test\ndeploy":         false,
		"pnpm test & pnpm test e2e": false,
		"FOO=1 pnpm test":           false,
	} {
		if got := s.Repeatable(command); got != want {
			t.Errorf("Repeatable(%q) = %v, want %v", command, got, want)
		}
	}
}
