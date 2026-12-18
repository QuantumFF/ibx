# A Mirror sits at the Checkout's own path under the mirror folder

A Checkout at `/home/me/src/app` has its Mirror at `.local/state/ibx/mirrors/home/me/src/app` under the Machine's home folder. A Run starts in the folder of the Mirror that matches the Sender's current folder. The Bash version used the same layout, and it lets later work rewrite paths with one known prefix in both directions.

`git ls-files --cached --others --exclude-standard` lists the files to copy, so the Mirror gets tracked files and untracked files that git doesn't ignore, with their uncommitted changes. `rsync --files-from` copies the list. A tracked file deleted on the Sender is still in the list, and `--delete-missing-args` deletes it from the Mirror. rsync's exit code 24, which means a file vanished during the copy, counts as success, because git and editors write and delete temporary files all the time.

## Consequences

- An untracked file deleted on the Sender is deleted from the Mirror too, because the record of the last sync ([ADR 0013](0013-files-come-back-by-comparing-with-the-last-sync.md)) still lists it.
- The git folder is not copied yet, so git commands in a Run don't work yet.
