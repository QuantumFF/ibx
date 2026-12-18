# The helper deletes old Mirrors and never one in use

A Mirror is deleted when its Checkout is gone from the Sender, after 14 days unused, or, oldest first, while the disk that holds it has less than 10% free. The helper does this on the Machine at the start of each Run, beside the Run rather than before it, so deleting a large Mirror doesn't delay the command. Problems come back in the Run's result, and the Sender prints them as an `ibx: ` message without failing the Run.

## Records and locks

The helper keeps a record for each Mirror in `mirror-records` under the Machine's state folder: the Mirror's path and when it was last used, by the time from [ADR 0013](0013-machine-readings-come-from-one-place.md), so tests can move time on. Beside each record is a lock file. Whatever uses a Mirror holds a shared `flock` on it, and deleting takes an exclusive lock without waiting, so a Mirror in use is skipped. A lock held by a process ends with that process, so a crash never leaves a Mirror marked in use.

Two things use a Mirror: a Run, for as long as it runs, and the copy before it. rsync starts on the Machine through `--rsync-path` as `ibx helper hold <mirror> rsync`, so the helper holds the lock for the whole copy and marks the Mirror used before any file arrives. Without that, a Mirror unused for 14 days could be deleted by another Run in the moment between the copy and the Run that follows. The Mirror's path travels in base64url, because that command line passes through the Machine user's login shell, and base64url needs no quoting in any shell.

Only a Mirror with a record is ever deleted, so a wrong path from the Sender can't delete anything else. A Mirror nested inside another, such as a worktree under `.claude/worktrees`, keeps its files when the outer one is deleted.

## Checkouts that are gone

Only the Sender can see whether a Checkout still exists. It keeps a list for each Machine of the Checkouts it has sent there, in `sent-mirrors` under its state folder. Before each Run it sends the Mirrors of Checkouts that no longer exist with the request, and drops them from its list once the helper says they are deleted. A Mirror in use stays on the list until a later Run.

## Considered options

- **The modification time of a file as the last use.** Rejected because the clock of a test build couldn't move it.
- **Deleting before the Run starts.** Rejected because deleting a Mirror with `node_modules` can take seconds, and short commands are meant to stay fast.
- **Asking the helper for its Mirrors and then sending which Checkouts are gone.** Rejected because it costs an SSH round trip on every Run.

## Consequences

- Two Senders with a Checkout at the same path share one Mirror ([ADR 0011](0011-a-mirror-sits-at-the-checkouts-own-path.md)). If one deletes its Checkout, the Mirror goes, and the other's next Run copies it in full again.
- A Machine with no Runs deletes nothing, since the helper only runs for a Run.
