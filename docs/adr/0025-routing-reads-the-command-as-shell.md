# Routing reads the command as shell, and the Project says which commands are heavy

Routing takes an agent's command line and a Project, and answers "send", "keep local", "keep local with advice", or "refuse" for a meaningless keep-local reason. `routing.Decide` holds the decision and gets the reading of files from its caller, so the written examples in its `testdata` and a replay of recordings can check it directly. `ibx route` is the hook in a neutral form: one JSON object in, one decision out. The adapter for each agent translates its own message into that request.

## Parsing, not matching text

The Bash version matched regular expressions against the raw command, so `git commit -m "fix pnpm"` looked like a `pnpm` call, and quoting, heredocs and `bash -c` fooled it. Routing parses the command with `mvdan.cc/sh/v3/syntax`, the parser behind `shfmt`, and looks at every simple command: inside pipelines, lists, subshells, `$(…)`, loops, and the script given to `bash -c` or `sh -c`. A word whose text Routing can't work out, such as `$(pick)` or a variable from the agent's environment, never matches anything. A command that doesn't parse stays local, since the agent's shell would reject it too. Wrappers that only start another command, such as `env`, `timeout`, `nice`, `nohup` and `setsid`, are looked through, and so are package runners, as the next section describes.

### Variables

Agents write `V="node node_modules/vitest/vitest.mjs run"; $V src/a.test.ts` to shorten a line that runs a tool several times, and `for c in lint typecheck test; do pnpm $c; done` to run several checks. Routing keeps the text that each variable was given in the command, in the order the command is written, and puts it in place of `$V`, `${V}` and `$PWD`. It splits an unquoted variable into words, as the shell does. A loop's variable holds each word of its list, and the command counts as heavy when any of them makes it heavy.

A value ends with the subshell that set it, and `bash -c '…'` starts with none. Routing follows assignments in every branch, so after an `if` the last one written counts. Arrays, forms such as `${V#x}`, values from `read` or `$(…)`, and a word with more than 16 possible texts count as unknown.

The reason in `IBX_LOCAL` still has to be written out.

Replaying 22,631 recorded commands that hold a `$` changed 22 decisions. 11 heavy commands are now sent, and 11 that also change git state now get advice.

## Scripts

On one Sender, a session wrote a script that started 24 `vitest` processes, ran it with `bash`, and took the computer to a load of 32 while the other Machine was free. Routing saw only `bash .stress.sh`. It now reads a script in two cases, and treats them differently.

**The command writes the script and runs it.** The text comes from a heredoc given to `cat` or `tee`, from `echo` or `printf`, or from a heredoc given straight to a shell, and Routing scans it as part of the command. A file that a redirect fills with a program's output counts as unknown, and an older copy on disk isn't read in its place. The Machine writes the script too, so the command can be sent, even when the script's path is outside the Checkout.

**The script is already on disk.** Routing reads a shell script of up to 256 KiB. One with a heavy command in it stays local, with advice and a log entry. It isn't sent, because a script that a Project keeps often needs the computer it is on. In three Projects, the scripts on disk with a heavy command in them included one that sets up a worktree and one that builds an app and starts it on an emulator here, and neither does its job on a Machine. The advice says how to settle it: a key for the script in `ibx.toml`, with `heavy` true or false. When the script is outside the Checkout or ignored by git, no Machine has it ([ADR 0019](0019-files-come-back-by-comparing-with-the-last-sync.md)), and the advice is to write its text in the command.

A key that matches the script decides before its text is read. Relative paths follow `cd` within the command. After a `cd` to a folder that Routing can't work out, a script on disk isn't looked for.

## The Checkout a command works in

An agent that coordinates others works in several git worktrees. It starts in one and writes `cd /src/shop-fix && pnpm test` for the next. Routing used to send the Checkout that the Session was in. On the Machine the `cd` then failed, or, after a `;`, the tests ran in the wrong Checkout and passed. In a log of 1,377 Runs, at least one Run had ended with exit code 0 that way. One Session noticed it, and from then on kept its checks in other worktrees on this computer.

Routing now follows `cd` and `pushd`, in the shell that runs them, so a `cd` in a pipe or a background part ends with it. It collects the folders that the command's parts work in. A folder that the command is still to create counts as its nearest existing parent. Parts that do the same in every folder, such as `set`, `echo` or `sleep`, don't count.

- **All in one Checkout:** that Checkout is copied, and its Project decides, with its own settings and whether it is turned on. When it isn't the Session's, the call names it in `--checkout`, and the Run starts at its root. This also sends commands from a Session that is outside any Checkout.
- **In two Checkouts, or partly in a Session's folder outside any:** the command stays local with advice to give each folder a command of its own. A Machine may have an old Mirror of the second one, so sending would read old files without an error. A relative `cd` out of the Session's Checkout counts as this case, because it means another folder when the Run starts elsewhere.
- **A heavy part in an existing folder outside any Checkout:** the command stays local with advice, because no Machine has the folder.

- **A part in a folder that Routing can't work out:** the command stays local with advice to write the full path. This covers `cd "$DIR"`, `popd` and `cd ~/src/shop`, which names another folder on the Machine. Sending such a command would risk the same silent pass, and it is rare: none of the 1,377 Runs used `~`, and 5 used a variable.

Options that change the folder, such as `pnpm -C`, aren't followed either; there the command fails on the Machine with an error that names the folder.

Replaying 1,447 logged commands from folders that still exist changed three decisions about Checkouts: two Runs that had failed in the wrong Checkout are now sent with the right one, and one command that works in two gets advice.

## Heavy commands come from the Project

A simple command is heavy when the longest key under `[commands]` in the Project's settings ([ADR 0012](0012-project-settings-in-ibx-toml.md)) whose words begin it has `heavy = true`. `pnpm test` matches `pnpm test --run x`; a key of one word, such as `pnpm`, matches every use of it, and a longer key with `heavy = false` can exempt one use again. Before the first word is compared, a path is reduced to its name unless the key holds a `/`, so `./node_modules/.bin/vitest` matches `vitest`. ibx has no built-in list of heavy tools ([ADR 0001](0001-general-tool-for-one-persons-machines.md)); the settings that `ibx project on` suggests are where common ones start.

### Each form a command takes

Agents start one tool in many forms: `pnpm exec vitest`, `npx vitest`, `pnpm --filter @scope/web exec vitest`, `pnpm -C apps/web exec tsc`, `pnpm -s typecheck`. With keys matched only against the literal words, a monorepo needed one key per package, selector and runner; one Project's `ibx.toml` grew to 308 keys. `commandline.Forms` lists the forms a command takes as each wrapper or runner is looked through, one step at a time, and the first form that any key matches decides:

- a wrapper such as `env`, `timeout` or `corepack` gives the command it starts;
- `bash scripts/check` and `./scripts/check` become `scripts/check`;
- the options of `pnpm`, `npm`, `yarn` and `bun` that select packages or change output, such as `--filter`, `-C`, `-r`, `-w`, `--prefix` and `-s`, are dropped, so `pnpm --filter web typecheck` becomes `pnpm typecheck`;
- `pnpm run test` becomes `pnpm test`, and `npm run-script` becomes `npm run`;
- `npx`, `pnpx`, `bunx`, `pnpm exec`, `pnpm dlx`, `npm exec`, `yarn exec` and `bun x` give the program they start;
- `pnpm X` and `yarn X` give `X` when `X` isn't one of the runner's own commands, since both run a script of that name or else the program, so `pnpm vitest` matches `vitest`. Their own commands, such as `add`, `install` and `publish`, stay, so `pnpm add -D vitest` doesn't match `vitest`.

Taking the first form that matches, rather than any heavy form, keeps exemptions working: a key `pnpm exec` with `heavy = false` exempts `pnpm --filter web exec vitest` although `vitest` is heavy. `Settings.ForCommand`, which gives a Run its key's settings such as `repeatable` and Project Secrets, matches through the same forms, so a command that routing sends gets the settings of the key that sent it.

## What stays on the Sender

These stay local whatever the Project says, because they only work with the person's own git folder, keys or accounts (story 68):

- git subcommands that change state or talk to a remote, such as `commit`, `checkout`, `push` and `fetch`. Reading ones, such as `status`, `diff`, `log`, `branch` with nothing to create, `stash list` and `config --get`, don't count.
- Tools that use the person's logins, such as `gh`, `az`, `aws`, `gcloud`, `kubectl`, `ssh` and `scp`, plus `sudo` and `doas`.
- A package manager's registry commands, such as `npm publish` or `pnpm login`, and `docker login` or `docker push`.

The list is about where a command can work, not about speed, so it is built in rather than a setting. A command with a heavy part and such a part is split when the other part is git, as the next section describes. Otherwise it stays local, with advice that names both and asks for them in separate calls (story 69). A command that already starts with `ibx` stays as it is.

## Git commands with a heavy part are split

An agent ran `git commit … && git log … && bun run check --near`. The whole line stayed on the Sender for its `git commit`, and the tests took it to a load of 27 on 12 cores while another Machine had 10 cores free. The advice came too late for that command, and agents went on writing such lines.

Routing now puts the call in the middle of the line: `git commit … && git log … && ibx run '…'`. The agent's shell still runs the line, so `&&`, `||`, `;` and `$?` mean what they meant. The Checkout is copied when the shell gets to the call, so the Run sees the commit before it, and the files a Run changed are back before a `git add` after it.

One stretch is sent, from the first heavy command to the last, as one Run. Two Runs could go to two Machines, and the second would miss what the first one built. Inside a list of `&&` and `||`, a stretch of several commands is taken only where grouping them changes nothing.

The line stays whole, with the advice, when a piece could miss something that another one left behind:

- **Files that aren't copied.** A Run's ignored files stay in the Mirror, so `pnpm build && pnpm publish` would publish an old build without an error. After the stretch, only git and programs that print or read copied files may follow. Before it, only those, `cd`, `sed` and Python given in the command may come, since an install or a generator often writes ignored files. A redirect to a file outside the Checkout, or to an ignored one, keeps the line whole too, and so does such a path in the stretch.
- **The shell's state.** Assignments, `export`, `set`, functions, background commands and `PIPESTATUS` don't cross to another shell. Neither does an `exit` inside the stretch.
- **A heavy command inside the same `if`, loop or subshell as the git command.**

The lists of programs are short on purpose: a program missing from them costs the advice that the agent got before, while a wrong one costs a false result.

Codex and Antigravity CLI always get whole calls, because their sandbox rules match only a line that is one `ibx run`. Claude Code gets them when its sandbox is on, since `excludedCommands` has to cover every command in the line ([agent hooks](../agent-hooks.md#ssh-inside-each-sandbox)). The hook looks for `sandbox.enabled` in the managed, user and project settings. It can't see one given with `--settings`; a split command then ends with exit code 125.

Replaying the 96 commands that one Project had kept local for git splits 60 of them.

## Keeping one command local

An agent keeps a command local by setting `IBX_LOCAL=<reason>` at its start, as a prefix of a command or as an assignment or `export`. Routing accepts the variable on any command of the line, not only the first, because agents in the Bash version's transcripts most often wrote it after a leading `cd`; text that only mentions it, such as `echo 'IBX_LOCAL=1'`, doesn't count. The value has to be written out and hold at least two words that say something; values such as `1`, `true` or `local`, a value taken from a variable, or an empty one are refused with an explanation, but only for a command that would have been sent. A command that is local anyway runs unchanged. The command keeps the variable, which the shell sets harmlessly, so the agent's own sandbox still applies.

The Bash version took `IBX_LOCAL=1` anywhere in the text. Agents learnt to add it whenever something went wrong, and about one heavy command in five stayed local with no way to tell why. Asking for a reason and logging it turns that into something a person can read and fix.

When the variable keeps a command local that would have been sent, the hook tells the agent in one sentence that it held for that command only. Without that, agents kept writing it on every later command in a session. An unreachable Machine is no reason to write it, since ibx then runs the command on the Sender itself ([ADR 0059](0059-a-run-whose-copy-fails-goes-elsewhere-and-the-sender-takes-it-when-nothing-else-is-reachable.md)). A command that is local anyway gets no message, since nothing went differently for it.

An unreachable Machine is refused as a reason, for a heavy command only. In the log of one Sender, 222 of the 411 heavy commands kept local with a reason blamed a Machine that was away, and in 59 of those the Machine had taken a Run without an error within 10 minutes of it. The check wants a Machine as the subject: a word for another computer, or the name of a Machine in the Pool, followed by a word such as "unreachable" or "offline". A reason that says what the Machines can't reach, such as "the test database, unreachable from other machines", passes. A command that would stay local anyway isn't refused. A wrong refusal costs the agent one more call with the reason in other words. Replaying 79,641 recorded commands refused 199 for this reason, and none of them gave another reason that needs this computer.

An instruction alone is refused too, for a heavy command only. One Session told its subagents to "run commands locally, not on another machine", and gave no cause. They wrote "the task says to run commands locally", which said something but not what this computer has that a Machine lacks. In one night about 170 commands stayed that could have gone to a Machine that was mostly idle. The check refuses a reason only when every word of it belongs to such a sentence, so "the task says to run it here because it needs the USB phone" passes. "My person asked for this machine" passes as well, since a person may decide that without giving a cause. The same replay refused 122 commands for this reason.

## What is logged

A command kept local with the agent's reason, or kept local with advice, gets an entry of kind `local` with the reason in `reason` ([ADR 0017](0017-the-sender-logs-each-run-as-a-json-line.md)). Ordinary local commands such as `ls` are not logged, because they would bury the entries that show what drives agents away from ibx. A sent command is logged by the Run it becomes.

## The rewritten command

A sent command, or the sent stretch of a split one, becomes one call, `ibx run --agent <name> '<command>'`. Codex matches its rules only against plain words and single-quoted strings, and `FOO=1 ibx …` doesn't match ([agent hooks](../agent-hooks.md#codex-rules-and-quoting)), so the agent travels as an option, not as `IBX_AGENT=…` in front. A command that holds a single quote travels as `--b64 <base64>`, because `'\''` doesn't parse for Codex. Building that line lives beside the decision, in `routing.Call`, and `ibx run` reads it back with `routing.ParseCall`, so the two can't drift apart. A Checkout other than the Session's travels the same way, in `--checkout` after the agent's options, so the sandbox rules that match the start of the call still hold. The call of an agent whose sandbox ibx leaves also carries `--sandboxed` after the agent, for the reason in [ADR 0032](0032-codex-runs-ibx-outside-its-sandbox-and-gets-sender-commands-back.md#commands-for-the-sender-are-handed-back).

## Turning Routing off

`ibx routing off` writes `routing-off` in ibx's settings folder ([ADR 0008](0008-development-builds-have-their-own-folders.md)), and `ibx routing on` removes it (story 72). While it exists every command stays local, before any Project is looked at, so a person can rule ibx out with one command when something breaks. Routing also applies only in a Project that is turned on ([ADR 0016](0016-turning-on-a-project-is-recorded-on-the-sender.md)).

## Replaying recordings

`ibx routing replay` runs recordings through the decision and prints only counts: how many records, how many agreed, and a table of expected against actual decisions. It reads JSON lines of `{"command", "expected"}`, the format of the written examples, and Claude Code transcripts. In a transcript, the Bash version's hook context says whether it sent a command or gave advice, so a transcript in which that hook answered at least once counts its other Bash calls as kept local. Transcripts where the hook never answered are skipped, since the Bash version wasn't active there. The heavy commands come from `--settings`, or from the Checkout the replay runs in. Recorded commands are private, so they never enter the repository and the replay prints them only with `--show`.

## Considered options

- **Regular expressions, as in the Bash version.** Rejected for the mistakes above, which the README of the Bash version lists.
- **A built-in list of heavy tools.** Rejected for [ADR 0001](0001-general-tool-for-one-persons-machines.md), and because whether `pnpm lint` is heavy depends on the Project.
- **Refusing a meaningless reason for every command.** Rejected because it would block harmless commands such as `IBX_LOCAL=1 ls` that would run locally anyway.
- **Patterns in keys, such as `pnpm * exec vitest`.** Rejected because each Project would still have to spell out every runner and selector, and a pattern can't tell an option's value from the command it precedes.
- **Any heavy form wins.** Rejected because a key with `heavy = false` could then never exempt a use that a runner leads to a heavy tool.

- **Sending every script with a heavy command in it.** Rejected for the scripts on disk that need this computer, described above.
- **Starting `ibx run` after a `cd` in the call, as `cd /src/shop-fix && ibx run …`.** Rejected because the sandbox rules of Codex and Antigravity CLI match only a call that starts with `ibx run`.
- **Copying every Checkout a command works in.** Rejected because a Run belongs to one Checkout in the log, the Queue, Rejoin and the copy back, and two commands do the same work.
- **Sending each heavy command of a line as its own Run.** Rejected because the Runs could go to different Machines, described above.
- **Splitting around logins and `sudo` too.** Rejected because such commands often publish or deploy what the heavy part built.
- **Refusing a line that mixes git with a heavy command.** Rejected because the agent would have to write the line again, and a line that can't be split still has to run somewhere.
- **Refusing "the Machines are full" too.** Rejected because a person may want a small command to run here rather than wait in the Queue.

## Consequences

- A heavy command hidden behind an alias, an array, a function that runs its arguments, or a variable whose value isn't written in the command isn't seen, and runs locally. Neither is one in a script that isn't for a shell, such as Python, or one piped into a shell.
- A Project whose settings name few commands routes few commands; the replay shows how far its settings are from what the Bash version did.
