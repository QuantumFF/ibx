# Machine settings change through the helper

[ADR 0005](0005-machines-keep-their-own-settings.md) keeps a Machine's settings on the Machine, and [ADR 0018](0018-runs-outlive-the-ssh-session.md) puts them in `settings.toml` in the Machine's state folder. Paused and the Run limit join `unattended_limit` in that file. Every Sender reads and changes them by asking the Machine's helper, so two Senders always see the same settings.

## One request for reading and changing

The helper has one request for settings. It carries a list of changes, each a setting's name and its value as a person typed it, and the helper answers with all the settings after the changes. A request without changes reads them. `ibx machine settings`, `pause`, `resume` and `set` all send it, and so will the dashboard and Availability Rules.

The settings are the fields of one Go struct, and each field's TOML name is the setting's name. The helper parses a value by the field's type: a duration, `true` or `false`, or a whole number where `none` means 0, no limit. Adding a setting is adding a field and, if it has limits, a line in its check. The helper checks the whole result before it writes anything, so a refused change leaves the file as it was.

A change rewrites only the keys it names and keeps every other key in the file, so a Sender with an older helper doesn't drop a setting that a newer one added. Changes take a lock file, `settings.lock`, and replace the file by renaming a new one over it, so two Senders changing settings at once don't lose either change and a reader never sees half a file.

## Refusing a Run

A Machine that is Paused, or already has as many unfinished Runs and reservations ([ADR 0036](0036-the-helper-reserves-room-when-the-sender-chooses-it.md)) as its Run limit, refuses to start a Run with a message saying why, which the Sender reports with exit code 125. Starting holds `start.lock` from the count until the supervisor is ready, so two Senders can't both take the last place. Attaching to a Run, Rejoin and stopping still work on a Paused or full Machine.

## An offline Machine

Reading or changing the settings of a Machine that ssh can't reach fails with a message that the Machine is offline and that its settings live on it. The Sender keeps no copy to fall back on, since a copy could be stale.

## Considered options

- **A request for each setting, or pause and resume as their own requests.** Rejected because Availability Rules and the dashboard add settings, and each would need its own request and client code.
- **Writing the whole struct back.** Rejected because it would drop keys that a newer helper wrote.
