# Setup Scripts live in `ibx.toml`, and each Machine records which version ran

[ADR 0004](0004-agents-write-setup-scripts.md) has agents write Setup Scripts that ibx replays. This records where the scripts live, when they replay, and how a failure keeps a Machine out of a Project.

## Where the scripts live

A Project's Setup Script is the `script` key of the `[setup]` table in `ibx.toml` ([ADR 0012](0012-project-settings-in-ibx-toml.md)), with `replay_on` naming the files whose change replays it. Keeping the text inside `ibx.toml` means the approval of Project settings ([ADR 0024](0024-a-person-approves-project-settings-in-a-terminal.md)) covers the script itself: a script in a file of its own could change through a pull while `ibx.toml` stayed trusted. Before running any script, the Sender calls `settings.RequireTrusted`.

A shared Setup Script is a file, `setup/<name>.sh`, in ibx's settings folder on the Sender ([ADR 0008](0008-development-builds-have-their-own-folders.md)), saved with `ibx setup share NAME`. A Project uses it by listing the name in `setup.shared`. It lives outside every repository for the same reason the personal settings file does: nothing reaches it through a clone or a pull, so it needs no approval, and a tool such as a language runtime isn't the property of any one Project. It runs in the home folder, before the Project's own script.

## When a script runs

The Sender works out a digest for each script: the shared one from its text, the Project's from its text and the contents of each file in `replay_on`. The helper keeps one record for each script under `setup/` in its state folder, holding the digest that last ran there and whether it succeeded. The record is on the Machine, not the Sender, so a shared script runs once for each Machine whichever Sender or Project asks first, and a new Machine has no record and gets every script before its first Run. A Project's own script has one record for each Mirror, not for each Machine, as [ADR 0054](0054-a-projects-setup-script-runs-once-per-mirror.md) records.

The report request ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)) carries the keys of the Project's scripts and returns their records. After choosing a Machine and updating the Mirror, the Sender starts each script whose digest differs from the record, or that never finished, as a Run of its own in the Mirror's root with `set -e`. The helper writes the record when that Run ends, so a script that finishes after the Sender lost its connection still counts. A second request for the same digest while one is going follows the Run already there, under the helper's start lock, so two Senders don't install the same tools at once. A script that was stopped leaves no record and runs again next time.

The output of a script that succeeded is dropped. The output of one that failed goes to the agent's standard error, followed by an `ibx: ` line that names the script, the Machine and how to fix it, and the command exits with 125 without running.

## A failed script keeps the Machine out of the Project

A record that says this digest failed makes the Chooser skip the Machine for the Project, with the reason in the log. The Machine comes back when the digest changes, because the agent saved a fixed script or a named file changed, or when `ibx setup retry` deletes the failed records, which suits a failure such as a lost network. The Sender doesn't try the next Machine in the same Run: a broken script would fail there too, and the agent gets the output sooner.

## `sudo`

A `sudo` command waits for a person's approval of its exact text, and the password reaches it as [ADR 0041](0041-sudo-commands-wait-for-approval-and-the-password-reaches-sudo-through-askpass.md) records.

## The Sender runs no Setup Scripts

A Run on the Sender is in place, in the real Checkout, where the agent's own environment already stands ([ADR 0037](0037-the-sender-runs-its-own-helper-without-ssh-in-the-real-checkout.md)). The Sender is never asked to replay a Setup Script and is never left out of a choice because one failed there.

## Considered options

- **A script file in the Checkout that `ibx.toml` names.** Rejected because trusting `ibx.toml` wouldn't cover the script's text.
- **Shared scripts in a repository of their own, or in each Project's `ibx.toml`.** Rejected because the same tool would be installed by several differing copies, and "once per Machine" needs one text.
- **Records on the Sender.** Rejected because a second Sender would run every script again, and a Machine reinstalled under the same name would look set up.
- **Trying the next Machine after a failure.** Rejected for the reason above.
