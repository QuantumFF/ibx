# Files come back by comparing both sides with the last sync

For each Mirror, the Sender keeps a record of every file as it was last synced: a SHA-256 of its content and type, and its size and modification time on the Mirror. The record lives in `sync/` under the Sender's state folder, one file for each Machine and Mirror, and a file lock serialises every sync of that Mirror. The Run itself runs outside the lock, so two Runs from one Checkout share the Mirror like two commands in one local folder.

## Sending

A push hashes each listed file, reusing the recorded hash while the file's size, modification time and change time stay the same. Files whose hash differs from the record, and recorded files that are gone from the Sender, go to the Mirror with `--delete-missing-args`. Hashes are taken before the copy, so a file the agent edits during the copy counts as changed on the Sender and is never overwritten later.

Before copying, the push asks the helper about the Mirror in one SSH session, `ibx helper probe`, which also marks the Mirror in use ([ADR 0021](0021-the-helper-deletes-old-mirrors.md)). It sends the unchanged files, which leave out Withheld Files the Machine has no permission for ([ADR 0023](0023-withheld-files-wait-for-a-permission-per-project-and-machine.md)), and gets back those missing from the Mirror, and it gets a fingerprint of the Mirror's copy of the git folder. Only the missing files go, with `--ignore-existing`, which never overwrites a file. A second Run's push therefore doesn't undo what a first Run has written there, and a Mirror deleted between Runs is filled again.

The fingerprint covers every name in the git folder, apart from the scratch files the copy skips ([ADR 0011](0011-a-mirror-sits-at-the-checkouts-own-path.md)), with the size, permissions and modification time in nanoseconds of each file that isn't an object. Objects and packs are named by their content, so their names are enough, and the walk needs no `stat` for them. `rsync --archive` keeps all of that, so a copy has the same fingerprint as the Sender's folder. Every rsync that ibx starts, in either direction, passes `--modify-window=-1`, which makes rsync compare modification times to the nanosecond. By default rsync skips a file whose size and whole-second modification time match, so a `git switch` between two branch names of the same length, in the same second as the last copy, left the old `HEAD` in the Mirror, and the next Run saw the old branch. A changed file in the Checkout of the same size had the same gap. Receivers older than rsync 3.1.3 ignore the negative value and compare seconds. The git folder is copied, by its own `rsync --delete` and outside the record, only when the Sender's fingerprint differs from the Mirror's. A commit in a Run, a `git status` that rewrote the index, or a Mirror deleted by hand all change the Mirror's fingerprint, so the next push copies the folder again.

Folders named `node_modules`, `.venv` or `.pnpm-store` are dependency folders. They are left out of the list even when git tracks them or doesn't ignore them, and the scan never enters them, so they never travel either way. A Machine installs its own with a Setup Script.

## Bringing files back

After the Run, `ibx helper scan` walks the Mirror on the Machine. It reports recorded files whose size, modification time or type changed, recorded files that are gone, and unrecorded files whose change time is newer than the previous scan, less two seconds for coarse file system clocks. Change time can't be set by a program, so a file a Run copies with an old modification time is still found. Only the change-time rule needs a walk over every folder; nothing is hashed on the Machine.

The Sender drops new files that `git check-ignore` ignores, unless they are inside a folder that `returned` in the Project settings names. It copies the rest into a folder inside the Checkout's git folder, on the same file system, and then decides each file on its own:

- The Run's version equals the record: nothing to do.
- The Sender's file still equals the record: the Run's version replaces it, by rename.
- The Sender already has the Run's version: nothing to do.
- Otherwise both sides changed. The Sender's version stays, the Run's goes to `<name>.ibx-conflict` beside it, and an `ibx:` line names both.

A file gone from the Mirror is deleted on the Sender only if the Sender's file still equals the record; otherwise ibx says it kept the file. The record then holds what each side agreed on, and a later push sends any file the agent kept. Deletions go first, so a Run that turned a file into a folder, or a folder into a file, gets its new files a place to land; a folder that the deletions left empty gives way to the file that replaces it. When the Sender's side still blocks the Run's file, because a folder holds files the deletions kept, such as ignored ones or ones the agent changed, or because the agent changed the file the Run turned into a folder, that counts as both sides changing: the Run's file goes to `<name>.ibx-conflict` beside the Sender's, or into a folder `<name>.ibx-conflict` when the Run made a folder, one `ibx:` line names both, and the other files come back as usual. Stopping instead would leave the record unsaved, and every Rejoin would stop at the same file. The next push then makes the Mirror match the Sender, replacing the Run's folder with the Sender's file. A link on the Sender where the Run's file needs a folder blocks it the same way, even a link to a folder: following it could put the Run's file outside the Checkout, so the file goes into `<link>.ibx-conflict`, and a file the Run deleted under such a link stays. When `<name>.ibx-conflict` already holds the other kind, a file where the Run's copy needs a folder or a folder where it needs a file, the copy takes the first of `<name>.ibx-conflict.2`, `.3` and so on that is free or holds the same kind, for the same reason: replacing what is there would lose an earlier copy, and stopping would repeat on every Rejoin. A folder copy that an earlier Pull left can hold a link the Run returned, even one to a folder outside the Checkout, so ibx checks the path inside it the way it checks the Checkout: when a link or a file stands where the Run's file needs a folder, or a folder with files stands where the file goes, the copy takes the next number too.

`.git` folders and files are never scanned, so commits and other git changes made in a Mirror don't come back. Files and folders whose names end in `.ibx-conflict` or `.ibx-conflict.<number>`, and everything inside such folders, are never sent or scanned. ibx drops every such path from the record when it reads it: a scan never sees one, so a path the record still held would count as a file the Run deleted, and the Sender's copy would go. Withheld Files never come back either ([ADR 0023](0023-withheld-files-wait-for-a-permission-per-project-and-machine.md)).

This step runs on its own, from the record and the Mirror, without knowing which Run changed the files, so Rejoin can bring back the files of a Run that finished while nobody waited.

## Considered options

- **rsync `--update`, as the Bash version did.** Rejected because it keeps whichever side is newer, gives no message and saves no copy, and never brings deletions back.
- **A modification-time marker set before the Run, as the Bash version did.** Rejected because it misses files written with an old time and belongs to one Run, so it can't serve Rejoin or a shared Mirror.
- **Hashing every file on the Machine.** Rejected because the Mirror holds dependency folders far larger than the Checkout; comparing size and times finds the candidates, and only those travel and get hashed.

## Consequences

- If ibx stops between the Run and bringing files back, the Run's changes stay in the Mirror and come back with the next Run, as long as the agent has not changed the same files.
- A Run that writes a large ignored folder other than a dependency folder, such as a build's output, makes the next scan list every file in it once, before the Sender drops them as ignored.
- A file listed by git that is gone by the time it is hashed or copied counts as deleted, and a file the scan reported that is gone by the time it is fetched is skipped, so programs that write temporary files never fail a sync.
