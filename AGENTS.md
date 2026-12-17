# ibx

Runs heavy commands from coding agents on a pool of the user's own machines and balances the load between them. A complete rewrite of the Bash version in `~/repos/playground/ibx-cachyos-offload`, which stays in use until this one replaces it.

## Checks

Run `scripts/check` before each commit. CI runs the same script.

Build into `bin/`. Agents on the maintainer's computer depend on the Bash version, which owns `~/.local/bin/ibx`, `~/.config/ibx` and `~/.local/state/ibx`, so give development builds and tests their own folders.

## Agent skills

### Issue tracker

Issues live in GitHub Issues on QuantumFF/ibx via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-role vocabulary (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: root `GLOSSARY.md` + `docs/adr/`. See `docs/agents/domain.md`.
