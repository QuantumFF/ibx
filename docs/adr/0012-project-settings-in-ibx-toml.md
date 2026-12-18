# Project settings live in `ibx.toml`, with personal overrides in the settings folder

A Project's settings live in `ibx.toml` at the root of each Checkout, and the team commits it. A person's own settings live in `projects/<id>.toml` under ibx's settings folder ([ADR 0008](0008-development-builds-have-their-own-folders.md)), so they never enter the repository. `ibx settings` prints both paths, the merged settings, and which file each value came from.

## Format

Both files are TOML, read with `github.com/BurntSushi/toml`. People and agents edit these files by hand, and TOML is what tools beside them use, such as `mise.toml` and `Cargo.toml`. That library has no dependencies of its own, so it adds little to the helper, which is built from the same program.

ibx refuses a file with a key it doesn't know, rather than ignoring it, so a misspelt setting can't go unnoticed. The error names the file, the line when the parser knows it, and the problem.

## Merging

The personal file overrides the Project's file value for value: a table such as `[commands."pnpm test"]` merges key by key, and a list replaces the Project's list whole. A personal file can therefore change one setting of one command without copying the rest. Each file is checked on its own before merging, so an error always names the file that caused it.

## Which Project a Checkout belongs to

`<id>` is the name of the main Checkout's folder and the first 12 hex digits of the SHA-256 of the absolute path of git's common folder (`git rev-parse --git-common-dir`). Every worktree of a clone shares that folder, so every Checkout of a Project finds the same personal file, as stories 18 and 93 need. The name makes the file easy to find; the hash keeps two clones with the same folder name apart.

## Considered options

- **JSON.** Needs no dependency, but people can't write a comment in it and its quoting is noisy for hand editing.
- **A personal file inside the Checkout, ignored by git, such as `ibx.local.toml`.** Rejected because each worktree would need its own copy, and a person who forgot the ignore rule would commit it.
- **A personal file in git's common folder.** Shared by worktrees, but it lives inside the repository's folder, where the spec says personal settings must not be, and tools that clean or copy `.git` would take it along.
- **The first commit's hash as the Project's identity.** Rejected because a repository with no commits has none, and two separate clones, such as a fork, would share personal settings.

## Consequences

- Moving or re-cloning a repository gives it a new identity, and its personal settings stay behind under the old one. `ibx settings` names the file it expects, so the person can move it.
- Other per-Project records on the Sender, such as permissions and approvals, can use the same identity.
- Worktrees on different branches read their own `ibx.toml`, so they see different Project settings when their committed files differ.
- An invalid settings file is a failure of ibx, so `ibx settings` exits with 125 and an `ibx: ` message, as [ADR 0010](0010-ibx-failures-exit-with-125.md) sets.
