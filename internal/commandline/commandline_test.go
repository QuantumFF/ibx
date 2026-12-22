package commandline_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/commandline"
)

func TestACommandIsLookedAtInEachFormItStartsThroughRunnersAndWrappers(t *testing.T) {
	for command, want := range map[string][]string{
		"pnpm --filter @shop/web exec vitest run":     {"pnpm --filter @shop/web exec vitest run", "pnpm exec vitest run", "vitest run"},
		"env CI=1 timeout 60 pnpm -s run test":        {"env CI=1 timeout 60 pnpm -s run test", "timeout 60 pnpm -s run test", "pnpm -s run test", "pnpm run test", "pnpm test"},
		"pnpm -C apps/web typecheck":                  {"pnpm -C apps/web typecheck", "pnpm typecheck", "typecheck"},
		"npx -y -p tsx tsx script.ts":                 {"npx -y -p tsx tsx script.ts", "tsx script.ts"},
		"npm -w apps/web run-script build":            {"npm -w apps/web run-script build", "npm run-script build", "npm run build"},
		"npm run --if-present test":                   {"npm run --if-present test", "npm run test"},
		"yarn --cwd web workspace @shop/web exec tsc": {"yarn --cwd web workspace @shop/web exec tsc", "yarn workspace @shop/web exec tsc", "yarn exec tsc", "tsc"},
		"bun run --filter web test":                   {"bun run --filter web test", "bun test"},
		"setsid -f nohup pnpm test":                   {"setsid -f nohup pnpm test", "nohup pnpm test", "pnpm test"},
		"pnpm add -D vitest":                          {"pnpm add -D vitest"},
		"pnpm install":                                {"pnpm install"},
		"pnpm exec":                                   {"pnpm exec"},
		"pnpm":                                        {"pnpm"},
		"timeout":                                     {"timeout"},
	} {
		var got []string
		for _, form := range commandline.Forms(strings.Fields(command)) {
			got = append(got, strings.Join(form, " "))
		}
		if !slices.Equal(got, want) {
			t.Errorf("Forms(%q) = %q, want %q", command, got, want)
		}
	}
}
