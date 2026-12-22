# The Sender logs each Run as one line of JSON in its state folder

When a Run ends, the Sender appends one JSON object on one line to `runs.jsonl` in its own state folder ([ADR 0008](0008-development-builds-have-their-own-folders.md)). The entry says what ran, where, for whom, when, with what exit code and why it went where it did. `ibx log` prints recent entries as a table for a person, and `ibx log --json` prints the same lines for an agent. Both filter by Checkout and by start time.

The Sender writes the log, not the helper, because only the Sender sees a Run from start to end: the choice of Machine, the sync, a failure of ibx before any Machine is reached, and a command kept local. Each Sender keeps its own log, so two Senders never write the same file.

## What an entry holds

- `kind` is `run` for a command sent to a Machine and `local` for one that ran on the Sender. `reason` says why that Machine was chosen, or why the command stayed local.
- `exit_code` is the code the caller saw. When ibx itself failed it is 125 ([ADR 0010](0010-ibx-failures-exit-with-125.md)), and `error` holds the message that followed `ibx: `. The entry is written in a deferred step of the Run, so every return path, failed or not, leaves one.
- `agent` comes from `ibx run --agent`, or else from `IBX_AGENT` in ibx's environment. Routing passes `--agent` when it rewrites a command, because the hook is the only part of ibx that knows which agent called ([ADR 0025](0025-routing-reads-the-command-as-shell.md)). A command typed by a person has none.
- `session` names the Session that sent the command, such as `t3code/812926a6-…` ([ADR 0062](0062-local-commands-are-found-among-the-running-programs.md)).
- `start` and `end` are in UTC with nanoseconds; `ibx log` shows them in local time.
- Fields with no value are left out, so a line holds only what applies to it.

The top-level fields describe the whole Run. A Run split into Parts will add a `parts` list with each Part's Machine, times and exit code, and keep the top level for the Run as a whole, so readers of today's entries keep working.

## Reading and writing safely

Several `ibx` processes run at once, so each write takes an exclusive `flock` on `runs.lock` and appends the line in one write. Readers take a shared lock. A reader skips a line that isn't valid JSON, such as one cut short by a full disk, and ignores fields it doesn't know.

When `runs.jsonl` reaches 8 MiB, the next write renames it to `runs.1.jsonl`, replacing the one before, and starts a new file. Reading covers both files. At roughly 500 bytes an entry and the Bash version's rate of about 640 commands a day, 8 MiB holds over three weeks, and the log never takes more than 16 MiB.

## Adding to the log

A new field is a new member of `runlog.Entry` with `omitempty`, filled in wherever the value becomes known. A part of ibx that keeps a command local, such as Routing, appends an entry with `runlog.Append` and kind `local`, and puts the agent's stated reason in `reason`.

## Considered options

- **The Bash version's plain text lines.** Rejected because an agent would have to parse free text, and story 30 asks for structured data.
- **SQLite.** Queries would be easier, but it needs cgo, which builds turn off ([ADR 0009](0009-the-sender-talks-to-the-helper-in-frames.md)), or a large pure-Go library in a program that is also the helper, and an agent can already read JSON lines with `jq`.
- **One file per Run.** Rejected because listing recent Runs would open thousands of files.
- **A log on each Machine, kept by the helper.** Rejected because it misses Runs that never reached a Machine and commands kept local.

## Consequences

- A Run that ibx itself never sees end, such as one whose `ibx` process is killed by a signal, leaves no entry. The work that stops Runs on Ctrl-C has to write the entry before ibx exits.
- Project Secrets must be hidden in `command` and `error` before they are written, as the spec requires of the log.
- The Chooser's reason for a Machine goes into `reason` unchanged, so it should read as a sentence a person understands.
