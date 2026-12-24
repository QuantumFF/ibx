# ibx

Runs heavy commands from coding agents on a pool of the user's own machines and balances the load between them. It replaced a Bash version, which ADRs mention for comparison and which is no longer installed.

## Checks

Run `scripts/check` before each commit; `--fix` formats the code first. CI runs the same script. T3 Code runs `scripts/setup-worktree` in each new worktree; run it by hand in a worktree made any other way.

Build into `bin/`. Agents on the maintainer's computer depend on the installed release, which owns `~/.local/bin/ibx`, `~/.config/ibx` and `~/.local/state/ibx`, so give development builds and tests their own folders.

The installed release can be older than `main`. Before you explain or debug how ibx behaves on this computer, run `ibx version` and read the source at that tag, such as `git show v0.2.0:cmd/ibx/main.go`.

## No comments

Code carries no comments, and that covers Go, shell scripts, and YAML and TOML config: names and types say what it does, an ADR in `docs/adr/` says why. When you'd reach for a comment, record a non-obvious decision in the ADR that covers it, or in a new one; when it would excuse a shortcut, fix the shortcut, in place if it is small or through a subagent if it needs more work. File an issue only when the fix waits on something outside this repository, such as an upstream release. Only tool directives (`//go:build`, `//go:embed`, `//go:generate`, `//nolint`, shebangs, `# shellcheck`) stay, with cgo preambles and generated files. `go test ./...` fails on any other comment (`internal/nocomments`).

## Docs

`docs/*.md` holds only what neither the code nor an ADR can: outside facts, measured numbers, and recipes that touch several files. Read the rules in `CODING_STANDARDS.md` before writing or changing a doc.

## Commit style

Commit subjects: `type(scope): summary`. Types: `feat`, `fix`, `perf`, `refactor`, `test`, `docs`, `build`, `ci`, `chore`. Scope names one Go package, or is left out. Summary: imperative, lowercase first word, no trailing period, in `GLOSSARY.md` terms, such as `feat(queue): start a Repeatable Run again on another Machine`. PR titles take the same form, since the squash merge uses the title as the commit subject.

## Agent skills

### Issue tracker

Issues live in GitHub Issues on QuantumFF/ibx via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-role vocabulary (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`), and one size label (`XS` to `XXL`) on every spec and ticket. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: root `GLOSSARY.md` + `docs/adr/`. See `docs/agents/domain.md`.
