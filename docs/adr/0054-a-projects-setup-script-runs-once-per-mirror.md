# A Project's Setup Script runs once per Mirror, and a shared one once per Machine

[ADR 0038](0038-setup-scripts-live-in-ibx-toml-and-each-machine-records-what-ran.md) keyed the record of a Project's Setup Script by the Project ID. That ID comes from git's common folder, so every git worktree of a Project shared one record on a Machine. Each worktree is its own Checkout with its own Mirror ([ADR 0011](0011-a-mirror-sits-at-the-checkouts-own-path.md)), and a Project's script runs in the Mirror's root, so the files it makes, such as `node_modules` from `pnpm install`, landed only in the Mirror of the worktree that asked first. The same command then failed in the Mirror of every other worktree. The record also outlived its Mirror: once the helper deleted a Mirror ([ADR 0021](0021-the-helper-deletes-old-mirrors.md)), the next Run copied the Checkout again into a Mirror without those files, and the record still said the script had run.

## Which scripts run where

- A shared Setup Script runs in the home folder and installs tools that outlive any one Checkout, such as a language runtime. It keeps one record per Machine, keyed by its name, as before.
- A Project's own Setup Script runs in the Mirror's root and prepares that Mirror. It keeps one record per Mirror, keyed by `mirrors.SetupKey`, a digest of the Mirror's path on the Machine. `replay_on` names files in that Checkout, so a worktree whose lock file changed replays the script in its own Mirror only.

A step that a Project needs once per Machine, such as a system package installed with `sudo`, belongs in a shared Setup Script. In the Project's own script it would run, and wait for a `sudo` approval, once for each Mirror.

## The record goes with its Mirror

The record of a Project's script lives in the helper's `setup/` folder beside the shared ones, named by `mirrors.SetupKey`. When the helper deletes a Mirror, for any of the reasons in ADR 0021, it deletes that record in the same step, so the next Mirror at that path gets the script again before its first Run.

## Consequences

- A failed Project script keeps the Machine out of that Checkout's Runs only. Another worktree of the Project still runs there, and runs the script in its own Mirror.
- `ibx setup retry` clears the failed records of the Checkout it runs in and of the shared scripts, not those of the Project's other worktrees.
- After an upgrade, each Mirror runs the Project's script once, since the records under the old key no longer match. Those old records stay on the Machine unused.

## Considered options

- **A record inside the Mirror, such as a file in its root.** Rejected because a `git clean -x` in a Run would delete it, and the script would run again for no reason.
- **One record per Project with a list of the Mirrors it ran in.** Rejected because two Runs in different worktrees would write the same file at once, and a changed `replay_on` file in one worktree would make every other worktree's entry look stale.
- **A setting that lets each Project choose per Machine or per Mirror.** Rejected because shared Setup Scripts already cover what runs once per Machine.
