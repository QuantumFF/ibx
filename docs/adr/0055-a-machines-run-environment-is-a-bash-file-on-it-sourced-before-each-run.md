# A Machine's Run Environment is a Bash file on it, sourced before each Run

The helper starts a Run with `bash -c` in the environment of a non-interactive SSH login ([ADR 0018](0018-runs-outlive-the-ssh-session.md)). That login skips the interactive setup of the person's shell, so on a Machine whose login shell is fish, folders such as those of mise's shims or rootless Docker were missing from `PATH` and `DOCKER_HOST` was unset. The Bash version of ibx set those itself with fixed values. This ibx gives each Machine a Run Environment instead: Bash lines the person writes, kept on that Machine.

## Where it lives and how it changes

The Run Environment is `run-env.sh` in the Machine's state folder, beside `settings.toml`, because a Machine keeps its own settings ([ADR 0005](0005-machines-keep-their-own-settings.md)) and every Sender then sees the same one. `ibx machine env NAME` prints it; `ibx machine env set NAME < FILE` saves it through the helper's `env` request, the way Machine settings change ([ADR 0034](0034-machine-settings-change-through-the-helper.md)). Printing never reads standard input. Saving refuses input of zero bytes, so a command run with an empty standard input never wipes the file; input of only blank lines deletes it. The file is replaced by a rename, so a Run never reads half of it. `ibx machine remove` deletes it ([ADR 0029](0029-adding-a-machine-checks-it-and-removing-it-deletes-ibxs-files.md)).

Before saving, the helper sources the new text once in a fresh `bash` and refuses it, keeping the old file, when that ends with a non-zero status. A file ending in `[ -d DIR ] && PATH=DIR:$PATH` for a folder that isn't there fails this way, and the person finds out when they save rather than on the next Run.

## How a Run reads it

The supervisor puts `. run-env.sh || { ...; exit 125; };` in front of the command in the same `bash -c`, on the same line so the command's own line numbers in errors don't change. Setup Scripts are Runs, so they get the same lines before their `set -e`. Sourcing in the Run's own shell lets the file use `$HOME`, `$(id -u)` and conditionals, and its exports reach every program the command starts. A file that ends with a non-zero status, a syntax error included, stops the Run before the command with an `ibx:` line naming the file, the Machine and `ibx machine env NAME`, and exit code 125 ([ADR 0010](0010-ibx-failures-exit-with-125.md)): running the command half set up would fail later with a less useful message. A Setup Script stopped this way counts as failed, so after fixing the file the person runs `ibx setup retry` ([ADR 0038](0038-setup-scripts-live-in-ibx-toml-and-each-machine-records-what-ran.md)).

The Sender has a Run Environment too when a person saves one for it; its in-place Runs source it like any other Machine's.

## Warning about missing programs

`ibx machine add`, and saving a Run Environment, ask the helper to run `command -v` for each program in the Run Environment, and warn without stopping when one is missing. The programs are the first word of each `[commands]` key with `heavy = true`, skipping variable assignments and relative paths, from the Checkout ibx runs in and from every Checkout the Sender knows. The warning names the Machine, the programs and `ibx machine env NAME`. A command such as `pnpm exec vitest` is checked only for `pnpm`.

## Considered options

- **One command that saves when standard input holds something and prints when it is empty.** Used in 0.2.0. Rejected because telling the two apart means reading to the end of standard input, and an agent's command can get a socket or pipe that nobody closes, so printing waited forever.
- **`BASH_ENV`.** Rejected because bash gives no status when that file fails, and every nested `bash` script in a Run would read it again.
- **Settings keys for `PATH` and named variables.** Rejected because a Machine's folders depend on `$HOME`, the user's ID and which tools are installed, which needs a shell, and each new variable would need a key.
- **A file the Sender keeps and sends with each Run.** Rejected for the reasons of [ADR 0005](0005-machines-keep-their-own-settings.md): a second Sender would not see it.
- **Running the login shell interactively.** Rejected because interactive setup prints banners, asks questions and differs between fish, zsh and bash.
