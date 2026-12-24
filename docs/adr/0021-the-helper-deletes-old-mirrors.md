# The helper deletes old Mirrors and never one in use

A Mirror is deleted when its Checkout is gone from the Sender, after 14 days unused, or, oldest first, while the disk that holds it has less than 10% free. The Run's supervisor ([ADR 0018](0018-runs-outlive-the-ssh-session.md)) does this on the Machine at the start of each Run, beside the Run rather than before it, so deleting a large Mirror doesn't delay the command. Problems come back in the Run's result, and the Sender prints them as an `ibx: ` message without failing the Run.

## Records and locks

The helper keeps a record for each Mirror in `mirror-records` under the Machine's state folder: the Mirror's path and when it was last used, by the time from [ADR 0020](0020-machine-readings-come-from-one-place.md), so tests can move time on. Beside each record is a lock file. Whatever uses a Mirror holds a shared `flock` on it, and deleting takes an exclusive lock without waiting, so a Mirror in use is skipped. A lock held by a process ends with that process, so a crash never leaves a Mirror marked in use.

Two things use a Mirror: a Run, for as long as it runs, and the copies before and after it. The supervisor holds the lock for the Run's whole life, so it outlives the SSH session with the Run and releases the lock when the command has ended. Every rsync that copies to or from a Mirror, including the copy of the git folder, starts on the Machine through `--rsync-path` as `ibx helper hold <mirror> rsync`, so the helper holds the lock for the whole copy and marks the Mirror used before any file arrives. Without that, a Mirror unused for 14 days could be deleted by another Run in the moment between the copy and the Run that follows. The Mirror's path travels in base64url, together with the folders it uses, because that command line passes through the Machine user's login shell, and base64url needs no quoting in any shell.

Every rsync also carries `--timeout` set to the 2 minutes after which a Machine counts as lost ([ADR 0018](0018-runs-outlive-the-ssh-session.md)), and rsync passes it on to its other end on the Machine. When the Sender goes away but the SSH server on the Machine keeps the session open, as Tailscale SSH did for hours, the rsync on the Machine would otherwise wait for data forever and the helper would hold the Mirror with it. With the limit, both ends give up after 2 minutes without data. A failed copy back ends the Run with its error, and a failed copy there sends the Run elsewhere ([ADR 0059](0059-a-run-whose-copy-fails-goes-elsewhere-and-the-sender-takes-it-when-nothing-else-is-reachable.md)). rsync sends its own keepalive messages while the limit is set, so a long copy that is still working isn't cut off. A test build shortens the limit through `IBX_TEST_LOST_AFTER`, as [ADR 0039](0039-a-lost-repeatable-run-starts-again-on-another-machine.md) describes.

Only a Mirror with a record is ever deleted, so a wrong path from the Sender can't delete anything else. A Mirror nested inside another, such as a worktree under `.claude/worktrees`, keeps its files when the outer one is deleted.

A Mirror also uses folders outside its own tree: the copy of the git folder sits under the main Checkout's path ([ADR 0011](0011-a-mirror-sits-at-the-checkouts-own-path.md)), and the Mirrors of its worktrees depend on it. A record lists these folders. Deleting a Mirror keeps every folder that another record lists, even inside the tree it deletes, and deletes the folders only it used.

## Checkouts that are gone

Only the Sender can see whether a Checkout still exists. It keeps a list for each Machine of the Checkouts it has sent there, in `sent-mirrors` under its state folder. Before each Run it sends the Mirrors of Checkouts that no longer exist with the request, and drops them from its list once the helper says they are deleted. A Mirror in use stays on the list until a later Run.

## Considered options

- **The modification time of a file as the last use.** Rejected because the clock of a test build couldn't move it.
- **Deleting before the Run starts.** Rejected because deleting a Mirror with `node_modules` can take seconds, and short commands are meant to stay fast.
- **Asking the helper for its Mirrors and then sending which Checkouts are gone.** Rejected because it costs an SSH round trip on every Run.

## Consequences

- Two Senders with a Checkout at the same path share one Mirror ([ADR 0011](0011-a-mirror-sits-at-the-checkouts-own-path.md)). If one deletes its Checkout, the Mirror goes, and the other's next Run copies it in full again.
- A Machine with no Runs deletes nothing, since the helper only runs for a Run.
