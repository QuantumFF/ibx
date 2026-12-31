# A Mirror sits at the Checkout's own path under the mirror folder

A Checkout at `/home/me/src/app` has its Mirror at `.local/state/ibx/mirrors/home/me/src/app` under the Machine's home folder. A Run starts in the folder of the Mirror that matches the Sender's current folder, or at the root of the Checkout that the call names ([ADR 0025](0025-routing-reads-the-command-as-shell.md#the-checkout-a-command-works-in)). The Bash version used the same layout, and it lets ibx rewrite paths with one known prefix in both directions.

`git ls-files --cached --others --exclude-standard` lists the files to copy, so the Mirror gets tracked files and untracked files that git doesn't ignore, with their uncommitted changes. `rsync --files-from` copies the list. A tracked file deleted on the Sender is still in the list, and `--delete-missing-args` deletes it from the Mirror. rsync's exit code 24, which means a file vanished during the copy, counts as success, because git and editors write and delete temporary files all the time.

## Paths in a Run

The helper rewrites paths, so the Mirror's own path never shows:

- In the command, an absolute path under the Checkout or its git folder on the Sender gets the Machine's mirror folder in front of it. A path counts only when it starts and ends at a path boundary, so `/home/me/src/app-other` stays as it is.
- In standard output and standard error, the mirror folder followed by `/` is removed, so the agent sees the Sender's paths and can open them. The rewrite works on the byte stream and holds back only a tail that could be the start of the mirror folder's path, so output keeps flowing.

When the mirror folder sits under a symlink, both its path and its resolved path are rewritten, because programs print either.

Paths inside files, such as a config file that names the Checkout, are not rewritten.

## The git folder

git's common folder is copied to its own path under the mirror folder, with `rsync --delete`, so the Mirror's history matches the Sender's after every sync. For an ordinary repository that folder is the Checkout's `.git`, so it lands inside the Mirror. For a git worktree it is the main repository's `.git`, and the helper writes the Mirror's `.git` file as a path relative to the Checkout, which holds on the Machine too because both sit under the same mirror folder. Worktrees of one repository share the copied common folder, and each keeps its own Mirror, `HEAD` and index.

The copy skips git's lock files and temporary object folders (`objects/incoming-*`, `objects/tmp_objdir-*`, temporary packs and loose objects). A lock copied mid-write would make every git command in the Mirror fail.

A commit made in a Run changes only the Mirror's copy, and the next sync replaces it. ibx never copies the git folder back.

## Considered options

- **A bind mount at the Checkout's path, in a user namespace.** Absolute paths inside files would work too. Rejected because unprivileged user namespaces are turned off on some distributions, such as Ubuntu from 24.04, and it needs the Checkout's parent folder to exist on the Machine.
- **A symlink at the Checkout's path.** Rejected because the Machine's user can't create `/home/me` unless its home folder has the same path, and a Machine that holds the real Checkout, such as the Sender, would collide with it.
- **`GIT_DIR` and `GIT_WORK_TREE` in the Run's environment, in place of the `.git` file.** Rejected because every git command in the Run inherits them, including one that works on another repository.

## Consequences

- An untracked file deleted on the Sender is deleted from the Mirror too, because the record of the last sync ([ADR 0019](0019-files-come-back-by-comparing-with-the-last-sync.md)) still lists it.
- `.git` is never in the file list, and a scan of the Mirror skips it, so nothing in it comes back to the Checkout. Code that deletes files from a Mirror has to leave it alone.
- The copied common folder of a worktree may sit inside another Checkout's Mirror, the main one's. Deleting a Mirror has to keep a git folder that another Mirror still points to.
- Every sync walks the whole git folder on both sides to compare fingerprints ([ADR 0019](0019-files-come-back-by-comparing-with-the-last-sync.md)), which grows with the number of loose objects, but copies it only when it differs.
