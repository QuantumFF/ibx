# A person approves Project settings in a terminal, and approvals wait in one list

Project settings that ibx didn't save on this Sender, such as an `ibx.toml` from a clone, a pull or a hand edit, run nothing until a person approves them (story 91). Approvals protect against mistakes, not against a hostile agent: agents already run as the person.

## What counts as trusted

`ibx.toml` is trusted when the SHA-256 of its current bytes is in the Project's record ([ADR 0016](0016-turning-on-a-project-is-recorded-on-the-sender.md)), either among the versions ibx saved or among the versions a person approved. The two lists stay apart so that `ibx project status` can say which one applies. An approval names one version of the file, so it holds until the file changes and holds again if the file changes back. Every worktree of the Project shares the record, so approving a version once covers every Checkout that holds it. The personal file in the settings folder needs no approval: it lives outside the repository, so nothing arrives in it through a clone or a pull.

The approval records the hash of the bytes the person was shown, not the bytes on disk when they answer. A file that changes while the question is open therefore stays waiting.

`settings.RequireTrusted` is the check that anything running a Setup Script calls first. Until Setup Scripts exist, `ibx settings` and `ibx project status` say when the settings wait.

## `ibx project save` needs no approval

An agent can save settings with `ibx project save`, and they are trusted at once. That agrees with the spec's rule that settings saved through ibx on this Sender are trusted. The approval exists so that a change can't arrive unnoticed through a pull or a clone. An agent that saves through ibx made the change on this Sender, in a session its person is running, and could as well run the Setup Script's commands directly. Asking the person about every agent edit would cost a question for each correction while adding no protection.

## One list of waiting approvals

`ibx approvals` lists everything that waits, each under a name such as `settings-` and 12 hex digits of a hash of the Project's ID and the file's hash, so an agent can tell its person what to approve. `ibx approve NAME` shows what is being approved and asks for a yes. Each kind of approval adds a source to the list in `internal/approval`; Project settings are the first, and the list shows the waiting approvals of the Checkout it runs in. `sudo` commands are the second ([ADR 0041](0041-sudo-commands-wait-for-approval-and-the-password-reaches-sudo-through-askpass.md)). The dashboard uses the same list across every Project ([ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md)), so the name includes the Project: two Projects with the same `ibx.toml` wait under different names.

`ibx approve` runs only when standard input is a terminal. An agent's commands don't run in one, so an agent can list approvals but can't give them by mistake, for example by piping `yes` into the command. This follows the spec's rule that approvals come from the dashboard or an interactive terminal.

## Considered options

- **Adding approved versions to the list of saved ones.** Rejected because `ibx project status` could then not tell the person who trusted the file.
- **Approving whatever the file holds when the person answers.** Rejected because a file changed after it was shown would be approved unseen.
- **Asking for approval inside `ibx project save`.** Rejected for the reasons above, and because an agent's command has no terminal to ask in.
