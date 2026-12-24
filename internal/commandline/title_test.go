package commandline_test

import (
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/commandline"
)

func TestTitleNamesTheWorkAndKindGroupsIt(t *testing.T) {
	heredoc := "cd /src/app && mkdir -p shots\ncat > /tmp/a.spec.ts <<'EOF'\nimport { test } from \"x\"\ntest(\"a\", () => {})\nEOF\ncp /tmp/a.spec.ts e2e/a.spec.ts\nPORT=4191 timeout 900 pnpm exec playwright test a --workers=4 2>&1 | tail -40\nrm -f e2e/a.spec.ts"
	tests := map[string]struct{ command, title, kind string }{
		"a plain command":             {"cargo test --workspace", "cargo test --workspace", "cargo test"},
		"a folder change first":       {"cd /src/app && pnpm exec vitest run src/cart > out 2>&1; rg FAIL out", "pnpm exec vitest run src/cart && rg FAIL out", "vitest run"},
		"files written before":        {heredoc, "pnpm exec playwright test a --workers=4", "playwright test"},
		"several steps":               {"set -e\na 1\nb 2\nc 3\nd 4", "a 1 && b 2 && c 3 && …", "a"},
		"a loop":                      {"for i in 1 2; do go test ./...; done", "go test ./...", "go test"},
		"only preparation":            {"echo hello; sleep 3", "echo hello && sleep 3", "echo hello"},
		"a Python module":             {"python3 -m pytest tests -q", "python3 -m pytest tests -q", "python3 -m pytest"},
		"a script":                    {"scripts/check --fix", "scripts/check --fix", "scripts/check"},
		"text the shell can't read":   {"\n  if then (\nmore", "if then (", "if then ("},
		"an argument on several rows": {"node -e 'a\n  b'", "node -e 'a b'", "node"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := commandline.Title(tt.command); got != tt.title {
				t.Errorf("the title is %q, want %q", got, tt.title)
			}
			if got := commandline.Kind(tt.command); got != tt.kind {
				t.Errorf("the kind is %q, want %q", got, tt.kind)
			}
		})
	}
}

func TestALongTitleIsCut(t *testing.T) {
	if got := []rune(commandline.Title("make " + strings.Repeat("é", 500))); len(got) != 240 || got[239] != '…' {
		t.Errorf("the title has %d characters and ends with %q", len(got), got[len(got)-1])
	}
}
