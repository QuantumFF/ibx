# Files come back by comparing both sides with the last sync

For each Mirror, the Sender keeps a record of every file as it was last synced: a SHA-256 of its content and type, and its size and modification time on the Mirror. The record lives in `sync/` under the Sender's state folder, one file for each Machine and Mirror, and a file lock serialises every sync of that Mirror. The Run itself runs outside the lock, so two Runs from one Checkout share the Mirror like two commands in one local folder.

## Sending

A push hashes each listed file, reusing the recorded hash while the file's size, modification time and change time stay the same. Files whose hash differs from the record, and recorded files that are gone from the Sender, go to the Mirror with `--delete-missing-args`. The rest go with `--ignore-existing`, which restores a file missing from the Mirror but never overwrites one. A second Run's push therefore doesn't undo what a first Run has written there, and a Mirror deleted between Runs is filled again. Hashes are taken before the copy, so a file the agent edits during the copy counts as changed on the Sender and is never overwritten later. The git folder is copied first, by its own `rsync --delete`, outside the record ([ADR 0011](0011-a-mirror-sits-at-the-checkouts-own-path.md)).

## Bringing files back

After the Run, `ibx helper scan` walks the Mirror on the Machine. It reports recorded files whose size, modification time or type changed, recorded files that are gone, and unrecorded files whose change time is newer than the previous scan, less two seconds for coarse file system clocks. Change time can't be set by a program, so a file a Run copies with an old modification time is still found. Only the change-time rule needs a walk over every folder; nothing is hashed on the Machine.

The Sender drops new files that `git check-ignore` ignores, unless they are inside a folder that `returned` in the Project settings names. It copies the rest into a folder inside the Checkout's git folder, on the same file system, and then decides each file on its own:

- The Run's version equals the record: nothing to do.
- The Sender's file still equals the record: the Run's version replaces it, by rename.
- The Sender already has the Run's version: nothing to do.
- Otherwise both sides changed. The Sender's version stays, the Run's goes to `<name>.ibx-conflict` beside it, and an `ibx:` line names both.

A file gone from the Mirror is deleted on the Sender only if the Sender's file still equals the record; otherwise ibx says it kept the file. The record then holds what each side agreed on, and a later push sends any file the agent kept.

`.git` folders and files are never scanned, so commits and other git changes made in a Mirror don't come back. Names ending in `.ibx-conflict` are never sent or scanned. Withheld Files never come back either ([ADR 0023](0023-withheld-files-wait-for-a-permission-per-project-and-machine.md)).

This step runs on its own, from the record and the Mirror, without knowing which Run changed the files, so Rejoin can bring back the files of a Run that finished while nobody waited.

## Considered options

- **rsync `--update`, as the Bash version did.** Rejected because it keeps whichever side is newer, gives no message and saves no copy, and never brings deletions back.
- **A modification-time marker set before the Run, as the Bash version did.** Rejected because it misses files written with an old time and belongs to one Run, so it can't serve Rejoin or a shared Mirror.
- **Hashing every file on the Machine.** Rejected because the Mirror holds dependency folders far larger than the Checkout; comparing size and times finds the candidates, and only those travel and get hashed.

## Consequences

- If ibx stops between the Run and bringing files back, the Run's changes stay in the Mirror and come back with the next Run, as long as the agent has not changed the same files.
- A Run that installs a large ignored folder, such as `node_modules`, makes the next scan list every file in it once, before the Sender drops them as ignored.
