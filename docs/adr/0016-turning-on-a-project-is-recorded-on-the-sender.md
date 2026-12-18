# Turning on a Project is recorded on the Sender, with the settings ibx saved

`ibx project on` turns on the Project of the Checkout it runs in. Routing applies only in a Project that is turned on (story 67), so the choice belongs to the person on this Sender, not to the repository: a committed `ibx.toml` doesn't turn a Project on for everyone who clones it.

## The record

Each Project has one record on the Sender, `projects/<id>.json` under ibx's state folder ([ADR 0008](0008-development-builds-have-their-own-folders.md)), with `<id>` the Project's identity from [ADR 0012](0012-project-settings-in-ibx-toml.md). Every worktree of a clone shares it, so turning on one Checkout turns on all of them. It holds:

- whether the Project is turned on;
- the SHA-256 of every `ibx.toml` content that ibx has written on this Sender.

`ibx.toml` counts as saved by ibx when the SHA-256 of its current bytes is in that list. The list keeps every version, not only the last, because worktrees on different branches can hold different versions of the file and each is still one that ibx wrote. Approving settings that ibx didn't save adds to the same record ([ADR 0024](0024-a-person-approves-project-settings-in-a-terminal.md)). The record goes in the state folder, not the settings folder, because people don't edit it.

## Saving through ibx

ibx writes `ibx.toml` in two places: `ibx project on` when the Checkout has none, and `ibx project save`, which reads the new file from standard input. Both check the file with the same rules as `ibx settings` and change nothing when it is invalid. An agent that edits the file by hand leaves settings that ibx didn't save, which wait for the person's approval before a Setup Script runs. Approvals protect against mistakes, not against a hostile agent, so `ibx project save` doesn't ask anyone: what it guards against is a change arriving unnoticed through a pull or a clone.

`ibx project on` keeps an existing `ibx.toml` as it is and doesn't count it as saved by ibx, because it came from somewhere else.

## Suggested settings

When there is no `ibx.toml`, ibx suggests one from files at the root of the Checkout. A table maps file names, such as `pnpm-lock.yaml` or `playwright.config.ts`, to commands that are heavy and Repeatable and to folders that come back after a Run. No package manager has code of its own ([ADR 0001](0001-general-tool-for-one-persons-machines.md)); supporting another one means adding a row. The suggestion is a start that the agent corrects, so a row lists the usual command names, not every script a Project might define. With nothing to suggest, ibx still writes an empty file, so that the agent has a file to correct and the record shows that ibx saved it.

## Considered options

- **A Project is turned on when `ibx.toml` exists.** Rejected because cloning a repository would then route commands without the person asking.
- **A marker in git's common folder.** Rejected for the reasons ADR 0012 gives for personal settings.
- **Only the hash of the last saved file.** Rejected because two worktrees on different branches would keep making each other's file look unsaved.
