package settings

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type hint struct {
	files    []string
	commands []string
	returned []string
}

var hints = []hint{
	{files: []string{"pnpm-lock.yaml"}, commands: []string{"pnpm test", "pnpm build", "pnpm lint"}},
	{files: []string{"package-lock.json"}, commands: []string{"npm test", "npm run build", "npm run lint"}},
	{files: []string{"yarn.lock"}, commands: []string{"yarn test", "yarn build", "yarn lint"}},
	{files: []string{"bun.lock", "bun.lockb"}, commands: []string{"bun test", "bun run build"}},
	{files: []string{"Cargo.lock"}, commands: []string{"cargo build", "cargo test", "cargo clippy"}},
	{files: []string{"go.mod"}, commands: []string{"go build ./...", "go test ./...", "go vet ./..."}},
	{files: []string{"uv.lock"}, commands: []string{"uv run pytest"}},
	{files: []string{"poetry.lock"}, commands: []string{"poetry run pytest"}},
	{files: []string{"Pipfile.lock"}, commands: []string{"pipenv run pytest"}},
	{files: []string{"Gemfile.lock"}, commands: []string{"bundle exec rake"}},
	{files: []string{"composer.lock"}, commands: []string{"composer test"}},
	{files: []string{"mix.lock"}, commands: []string{"mix compile", "mix test"}},
	{files: []string{"pom.xml"}, commands: []string{"mvn package", "mvn test"}},
	{files: []string{"gradlew"}, commands: []string{"./gradlew build", "./gradlew test"}},
	{files: []string{"playwright.config.ts", "playwright.config.js", "playwright.config.mjs", "playwright.config.cjs"}, returned: []string{"test-results", "playwright-report"}},
	{files: []string{"cypress.config.ts", "cypress.config.js", "cypress.config.mjs", "cypress.config.cjs"}, returned: []string{"cypress/screenshots", "cypress/videos"}},
}

type Suggestion struct {
	Content []byte
	From    []string
}

func Suggest(root string) Suggestion {
	var from, commands, returned []string
	for _, h := range hints {
		for _, name := range h.files {
			if _, err := os.Stat(filepath.Join(root, name)); err == nil {
				from = append(from, name)
				commands = append(commands, h.commands...)
				returned = append(returned, h.returned...)
				break
			}
		}
	}
	slices.Sort(commands)
	slices.Sort(returned)
	commands = slices.Compact(commands)
	returned = slices.Compact(returned)

	var b bytes.Buffer
	if len(returned) > 0 {
		quoted := make([]string, len(returned))
		for i, r := range returned {
			quoted[i] = strconv.Quote(r)
		}
		fmt.Fprintf(&b, "returned = [%s]\n", strings.Join(quoted, ", "))
	}
	for _, c := range commands {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "[commands.%s]\nheavy = true\nrepeatable = true\n", strconv.Quote(c))
	}
	return Suggestion{Content: b.Bytes(), From: from}
}
