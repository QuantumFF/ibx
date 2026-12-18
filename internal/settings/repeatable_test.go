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

func TestACommandTakesTheSettingsOfTheLongestCommandItStartsWith(t *testing.T) {
	s := settings.Settings{Commands: map[string]settings.Command{
		"pnpm test":     {Secrets: []string{"DB_URL"}},
		"pnpm test e2e": {Secrets: []string{"DB_URL", "API_KEY"}},
		"./deploy":      {Withheld: []string{".env"}},
		"pnpm lint":     {Heavy: true},
	}}
	for command, want := range map[string]bool{
		"pnpm test --filter shop": true,
		"pnpm test && echo done":  true,
		"pnpm test e2e --headed":  true,
		"./deploy staging":        true,
		"pnpm lint":               false,
		"echo pnpm test":          false,
		"pnpm testing":            false,
	} {
		if got := s.ForCommand(command).NeedsPermission(); got != want {
			t.Errorf("ForCommand(%q).NeedsPermission() = %v, want %v", command, got, want)
		}
	}
	if got := s.ForCommand("pnpm test e2e").Secrets; len(got) != 2 {
		t.Errorf("pnpm test e2e needs the Project Secrets %q, want DB_URL and API_KEY from the longer key", got)
	}
}

func TestACommandStartedThroughARunnerTakesItsToolsSettings(t *testing.T) {
	s := settings.Settings{Commands: map[string]settings.Command{
		"vitest":         {Heavy: true, Repeatable: true, Secrets: []string{"DB_URL"}},
		"pnpm typecheck": {Heavy: true, Repeatable: true},
		"pnpm exec":      {Heavy: false},
		"./scripts/e2e":  {Heavy: true},
	}}
	for command, want := range map[string]settings.Command{
		"vitest run":                             s.Commands["vitest"],
		"pnpm --filter @shop/web exec vitest":    s.Commands["pnpm exec"],
		"pnpm --filter @shop/web vitest run":     s.Commands["vitest"],
		"npx vitest":                             s.Commands["vitest"],
		"./node_modules/.bin/vitest":             s.Commands["vitest"],
		"pnpm -C apps/web typecheck":             s.Commands["pnpm typecheck"],
		"pnpm --filter=./apps/web run typecheck": s.Commands["pnpm typecheck"],
		"env CI=1 timeout 600 pnpm -s typecheck": s.Commands["pnpm typecheck"],
		"pnpm add vitest":                        {},
		"scripts/e2e":                            {},
	} {
		got := s.ForCommand(command)
		if got.Heavy != want.Heavy || got.Repeatable != want.Repeatable || len(got.Secrets) != len(want.Secrets) {
			t.Errorf("ForCommand(%q) = %+v, want %+v", command, got, want)
		}
	}
	if !s.Repeatable("pnpm --filter @shop/web vitest run") {
		t.Errorf("pnpm --filter @shop/web vitest run isn't repeatable, want vitest's setting")
	}
}
