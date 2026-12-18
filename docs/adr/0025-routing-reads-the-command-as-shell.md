# Routing reads the command as shell, and the Project says which commands are heavy

Routing takes an agent's command line and a Project, and answers "send", "keep local", "keep local with advice", or "refuse" for a meaningless keep-local reason. `internal/routing` holds the decision with no input or output, so the written examples in its `testdata` and a replay of recordings can check it directly. `ibx route` is the hook in a neutral form: one JSON object in, one decision out. The adapter for each agent translates its own message into that request.

## Parsing, not matching text

The Bash version matched regular expressions against the raw command, so `git commit -m "fix pnpm"` looked like a `pnpm` call, and quoting, heredocs and `bash -c` fooled it. Routing parses the command with `mvdan.cc/sh/v3/syntax`, the parser behind `shfmt`, and looks at every simple command: inside pipelines, lists, subshells, `$(…)`, loops, and the script given to `bash -c` or `sh -c`. Words that aren't plain text, such as `$VAR`, never match anything. A command that doesn't parse stays local, since the agent's shell would reject it too. Wrappers that only start another command, such as `env`, `timeout`, `nice` and `nohup`, are looked through.

## Heavy commands come from the Project

A simple command is heavy when the longest key under `[commands]` in the Project's settings ([ADR 0012](0012-project-settings-in-ibx-toml.md)) whose words begin it has `heavy = true`. `pnpm test` matches `pnpm test --run x`; a key of one word, such as `pnpm`, matches every use of it, and a longer key with `heavy = false` can exempt one use again. Before the first word is compared, a path is reduced to its name unless the key holds a `/`, so `./node_modules/.bin/vitest` matches `vitest`. ibx has no built-in list of heavy tools ([ADR 0001](0001-general-tool-for-one-persons-machines.md)); the settings that `ibx project on` suggests are where common ones start.

## What stays on the Sender

These stay local whatever the Project says, because they only work with the person's own git folder, keys or accounts (story 68):

- git subcommands that change state or talk to a remote, such as `commit`, `checkout`, `push` and `fetch`. Reading ones, such as `status`, `diff`, `log`, `branch` with nothing to create, `stash list` and `config --get`, don't count.
- Tools that use the person's logins, such as `gh`, `az`, `aws`, `gcloud`, `kubectl`, `ssh` and `scp`, plus `sudo` and `doas`.
- A package manager's registry commands, such as `npm publish` or `pnpm login`, and `docker login` or `docker push`.

The list is about where a command can work, not about speed, so it is built in rather than a setting. A command with a heavy part and such a part stays local, with advice that names both and asks for them in separate calls (story 69). A command that already starts with `ibx` stays as it is.

## Keeping one command local

An agent keeps a command local by setting `IBX_LOCAL=<reason>` at its start, as a prefix of a command or as an assignment or `export`. Routing accepts the variable on any command of the line, not only the first, because agents in the Bash version's transcripts most often wrote it after a leading `cd`; text that only mentions it, such as `echo 'IBX_LOCAL=1'`, doesn't count. The value has to be written out and hold at least two words that say something; values such as `1`, `true` or `local`, a value taken from a variable, or an empty one are refused with an explanation, but only for a command that would have been sent. A command that is local anyway runs unchanged. The command keeps the variable, which the shell sets harmlessly, so the agent's own sandbox still applies.

The Bash version took `IBX_LOCAL=1` anywhere in the text. Agents learnt to add it whenever something went wrong, and about one heavy command in five stayed local with no way to tell why. Asking for a reason and logging it turns that into something a person can read and fix.

## What is logged

A command kept local with the agent's reason, or kept local with advice, gets an entry of kind `local` with the reason in `reason` ([ADR 0017](0017-the-sender-logs-each-run-as-a-json-line.md)). Ordinary local commands such as `ls` are not logged, because they would bury the entries that show what drives agents away from ibx. A sent command is logged by the Run it becomes.

## The rewritten command

A sent command becomes one call, `ibx run --agent <name> '<command>'`. Codex matches its rules only against plain words and single-quoted strings, and `FOO=1 ibx …` doesn't match ([agent hooks](../agent-hooks.md#codex-rules-and-quoting)), so the agent travels as an option, not as `IBX_AGENT=…` in front. A command that holds a single quote travels as `--b64 <base64>`, because `'\''` doesn't parse for Codex. Building that line lives beside the decision, in `routing.Call`, and `ibx run` reads it back with `routing.ParseCall`, so the two can't drift apart. The call of an agent whose sandbox ibx leaves also carries `--sandboxed` after the agent, for the reason in [ADR 0032](0032-codex-runs-ibx-outside-its-sandbox-and-gets-sender-commands-back.md#commands-for-the-sender-are-handed-back).

## Turning Routing off

`ibx routing off` writes `routing-off` in ibx's settings folder ([ADR 0008](0008-development-builds-have-their-own-folders.md)), and `ibx routing on` removes it (story 72). While it exists every command stays local, before any Project is looked at, so a person can rule ibx out with one command when something breaks. Routing also applies only in a Project that is turned on ([ADR 0016](0016-turning-on-a-project-is-recorded-on-the-sender.md)).

## Replaying recordings

`ibx routing replay` runs recordings through the decision and prints only counts: how many records, how many agreed, and a table of expected against actual decisions. It reads JSON lines of `{"command", "expected"}`, the format of the written examples, and Claude Code transcripts. In a transcript, the Bash version's hook context says whether it sent a command or gave advice, so a transcript in which that hook answered at least once counts its other Bash calls as kept local. Transcripts where the hook never answered are skipped, since the Bash version wasn't active there. The heavy commands come from `--settings`, or from the Checkout the replay runs in. Recorded commands are private, so they never enter the repository and the replay prints them only with `--show`.

## Considered options

- **Regular expressions, as in the Bash version.** Rejected for the mistakes above, which the README of the Bash version lists.
- **A built-in list of heavy tools.** Rejected for [ADR 0001](0001-general-tool-for-one-persons-machines.md), and because whether `pnpm lint` is heavy depends on the Project.
- **Refusing a meaningless reason for every command.** Rejected because it would block harmless commands such as `IBX_LOCAL=1 ls` that would run locally anyway.

## Consequences

- A heavy command hidden behind a variable, an alias or a function defined elsewhere isn't seen, and runs locally.
- A Project whose settings name few commands routes few commands; the replay shows how far its settings are from what the Bash version did.
