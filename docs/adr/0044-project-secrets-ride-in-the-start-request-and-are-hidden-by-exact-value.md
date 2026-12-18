# Project Secrets ride in the start request and are hidden by their exact value

Stories 88, 89, 90 and 95 ask that a person enter a Project Secret once, that it reach Runs only on Machines they allow, that it stay out of files, output and the log, and that ibx ask each time when there is no keyring. `internal/secrets` stores them and hides them; `internal/run` decides which Runs get them.

## Where a secret is kept

A Project Secret lives in the Sender's keyring through `internal/keyring` ([ADR 0041](0041-sudo-commands-wait-for-approval-and-the-password-reaches-sudo-through-askpass.md)), under the service `ibx Project Secrets` (or `ibx-dev ...`) and the name `<Project>/<NAME>`, with the Project's identity from [ADR 0012](0012-project-settings-in-ibx-toml.md). Every Checkout of the Project, worktrees included, finds the same entry. `ibx secret set NAME` asks for the value in a terminal and saves it; `ibx secret delete NAME` deletes it; `ibx secret list` names the secrets the Project settings mention and whether each is saved. The keyring can't list entries for a service, so the list comes from the settings. The dashboard calls the same functions.

`ibx secret set` without a usable keyring fails and says ibx asks each time, rather than saving the value anywhere else.

## Which Runs get which secrets

`[commands."<command>"]` in the Project settings names the `secrets` a command needs and the `withheld` files it needs. A Run takes the settings of the longest key whose words begin its command, the rule Repeatable already used, but unlike Repeatable it also matches a command with shell operators after those words: `pnpm test && echo done` still needs what `pnpm test` needs. Giving a secret to more of a command line costs nothing, since the agent already runs as the person, while missing one would send the Run to a Machine it can't use. Only the named secrets reach the Run, so a Run that needs none never touches the keyring.

Before choosing a Machine, the Sender takes each needed secret from the keyring. A missing one is asked for in a terminal and saved; without a keyring it is asked for every Run and never saved. With no terminal, the Run fails with 125 and names what the person should run ([ADR 0010](0010-ibx-failures-exit-with-125.md)); it never asks an agent. A Rejoin needs no secret, because the Run already has them.

## Only allowed Machines

The permission that lets a Project's Withheld Files onto a Machine covers its Project Secrets ([ADR 0023](0023-withheld-files-wait-for-a-permission-per-project-and-machine.md)). A Run whose command needs a secret or a Withheld File sets `Permission` in the Chooser's needs, and the Chooser ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)) leaves out every Machine without the permission, with a reason that names `ibx permission allow`. The Sender always counts as allowed, because the secrets and files are already there. A Machine without the permission is a *never* Machine in the Chooser's kinds ([ADR 0042](0042-each-machine-keeps-a-queue-of-the-runs-waiting-for-it.md)): only a person ends that, with `ibx permission allow`, so waiting for it would never end. When every Machine is never, the Run ends with 125 and the reason names the command. An allowed Machine that is full or held back by a rule still makes the Run wait in the Queue. A Run that needs neither still goes to any Machine, and its Withheld Files stay behind as before.

## How a secret reaches the Run

The secrets ride in the start request on the helper's standard input over SSH, beside the `sudo` password, never in an argument. The helper writes the request file without them and hands both to the supervisor as one JSON value through the pipe that [ADR 0041](0041-sudo-commands-wait-for-approval-and-the-password-reaches-sudo-through-askpass.md) made for the password. The supervisor adds each secret to the environment of the Run's `bash` only. Setup Scripts don't get them.

## Hiding

The supervisor replaces each exact value with `[hidden Project Secret NAME]` in the Run's output before writing it to the output file on the Machine ([ADR 0018](0018-runs-outlive-the-ssh-session.md)), so the agent, a Rejoin reading from an offset, and the disk all see the hidden form. The replacement is streaming: it holds back only a tail of output that could still become a secret, so progress lines don't wait. Where two secrets could match at the same place, the longer wins, so a secret inside another doesn't leave the rest of the longer one showing. The same writer, `internal/replace`, rewrites Mirror paths in output ([ADR 0011](0011-a-mirror-sits-at-the-checkouts-own-path.md)), and hiding runs before it.

The `sudo` password a Setup Script gets is hidden the same way, as `[hidden sudo password]` ([ADR 0041](0041-sudo-commands-wait-for-approval-and-the-password-reaches-sudo-through-askpass.md)).

The Sender hides the values in the Run log entry's command, reason and error, and in the error it prints. A value the command changed, for example by encoding it, can't be hidden.

## Tests

The container tests search the whole disk of each Machine and the Sender's home for a known value. BusyBox `grep` has no `--exclude-dir`, so `harness.Machine.FilesContaining` walks the top-level folders itself. It reads `/usr` only for files changed since the container started, because the image's files take most of the time and can't hold a value a test made; a `sudo` command that writes there writes a new file.

## Considered options

- **Every saved secret for every Run on an allowed Machine.** Rejected because without a keyring each Run would ask for every secret, and a Run that needs none would still carry them.
- **Secrets in a file in the Run's folder that the supervisor deletes after reading.** Rejected because the value would touch the Machine's disk.
- **Hiding on the Sender only.** Rejected because the output file on the Machine would keep the value, and a Rejoin reads that file.
- **A permission of its own for secrets.** Rejected in [ADR 0023](0023-withheld-files-wait-for-a-permission-per-project-and-machine.md).
