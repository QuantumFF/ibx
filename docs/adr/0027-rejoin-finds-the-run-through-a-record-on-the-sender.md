# Rejoin finds the Run through a record on the Sender

Before it starts a Run, the Sender writes a record in `rejoin/` under its state folder, named after the Checkout, the subfolder and the command. The record holds the Run's identifier, its Machine and a fingerprint of the synced files: a SHA-256 over the path and content hash of every file the push would list ([ADR 0019](0019-files-come-back-by-comparing-with-the-last-sync.md)), taken just before the push. The hashes reuse the sync record, so the fingerprint costs a stat for each unchanged file.

A request with a record whose fingerprint matches the Checkout now, on a Machine still in the Pool, Rejoins that Run: it attaches at offset 0 ([ADR 0018](0018-runs-outlive-the-ssh-session.md)), gets the output from the start, and brings files back as after any Run. Anything else gets a fresh Run, which replaces the record. An agent that edits a file during the push gets a fresh Run next time, because the fingerprint was taken before.

The Sender deletes the record once it has delivered the Run's result, so sending the same command after a Run that ended in the agent's sight starts a fresh Run instead of replaying the old one. If ibx dies after the result but before the record is deleted, the next request replays the Run and brings its files back again, which changes nothing.

A Rejoin skips the push. A push restores files missing from the Mirror, so it would undo a deletion the Run has made in the meantime.

When the Run is already gone from the Machine, because its folder outlived the unattended limit, the helper answers the attach with a result whose ending is `gone`, and the Sender starts a fresh Run. The same answer during a reconnect is an ibx failure.

Records older than a day are deleted whenever a record is written, so records of commands never sent again don't pile up. A Run that has gone on for more than a day can no longer be Rejoined.

The log entry of a Rejoin names the Rejoined Run, sets `rejoined`, and gives the Rejoin as the reason for its Machine.

## Considered options

- **The helper finds a matching Run itself.** Rejected because the Sender has to know which Machine to ask once the Pool has several, and the helper can't tell a result already delivered from one nobody read.
- **Matching on the log.** Rejected because an agent's time limit may kill ibx before it writes the entry.
- **Pushing before a Rejoin, as before a Run.** Rejected for the reason above.
- **Adding the git folder's fingerprint ([ADR 0019](0019-files-come-back-by-comparing-with-the-last-sync.md)) to the record.** Rejected because `git status` rewrites the index, and an agent whose command timed out often runs it before sending the command again, which would turn every such retry into a fresh Run. Story 23 asks for a fresh Run when the files change; the files are what the Run's command reads. A request is Rejoined only while the record exists, before the result has been delivered, so a commit or a `git switch` after a Run the agent saw end always gets a fresh Run, and that Run sees the new git folder.

## Consequences

- Two agents that send the same command with the same files at the same time share one Run, as they would share its result.
- A commit with no change to the files still Rejoins, since the files are what the Run sees.
