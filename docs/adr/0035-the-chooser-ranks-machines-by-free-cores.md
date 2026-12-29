# The Chooser ranks Machines by free cores and lets the Mirror decide a close call

Before each new Run, the Sender asks every Machine in the Pool for its state and hands the answers to the Chooser, `chooser.Choose` in `internal/chooser`. The Chooser reads nothing and writes nothing. It returns a Machine and a reason, or no Machine and the reason to wait. The Sender writes the reason into the Run's log entry ([ADR 0017](0017-the-sender-logs-each-run-as-a-json-line.md)). A Rejoin skips the Chooser and goes to the Machine that holds the Run ([ADR 0027](0027-rejoin-finds-the-run-through-a-record-on-the-sender.md)).

## What a Machine reports

The helper answers a report request ([ADR 0009](0009-the-sender-talks-to-the-helper-in-frames.md)) with its operating system and processor type, its core count, the 1-minute load average, its memory, its unfinished Runs from every Sender and the reservations for Runs about to start ([ADR 0036](0036-the-helper-reserves-room-when-the-sender-chooses-it.md)), and its settings, Paused and the Run limit among them ([ADR 0034](0034-machine-settings-change-through-the-helper.md)). The readings come from `internal/readings` ([ADR 0020](0020-machine-readings-come-from-one-place.md)), so a test build can set them.

The operating system and processor type are the helper's own `GOOS` and `GOARCH`. The helper is built for the Machine's processor, so they match the Machine.

The state of the Mirror comes from the Sender alone. The Mirror is missing when the Sender has no sync record for it ([ADR 0019](0019-files-come-back-by-comparing-with-the-last-sync.md)) or no longer remembers sending it, which happens once the helper has deleted it ([ADR 0021](0021-the-helper-deletes-old-mirrors.md)). It is behind when a file in the Checkout differs from that record, and up to date otherwise. Working this out needs no extra SSH session.

## Free room

A Machine's free room is its cores less the load average or its unfinished Runs, whichever is larger. The load average lags by up to a minute, so a Run that started a moment ago may not show in it yet. Counting each unfinished Run as at least one busy core covers that gap.

The load average is one reading. A CPU share needs two readings of CPU time and a wait between them on every request. A test build can set the load average in `test-readings.json`, and container Machines need that, because they all see the host's `/proc/loadavg`.

Free room counts cores, not a share of them. A 32-core Machine with 16 busy has more room than an idle 4-core Machine, and finishes a test suite sooner.

## Choosing

A Machine is never chosen when:

- it gave no answer, or ssh failed;
- it can't run ibx, such as a Mac;
- its operating system or processor type differs from the `os` or `arch` in the Project settings;
- it is Paused;
- it has as many unfinished Runs as its Run limit;
- it has less free memory than the Run needs.

Among the rest, the Machine with the most free room wins. A Machine within one core, or a tenth of the most free room if that is larger, counts as a close call. In a close call, an up-to-date Mirror beats one that is behind, and one that is behind beats a missing one. Then more free room wins, then more free memory, then the earlier Machine in the Pool. Memory decides only ties because a Run's memory need already excludes Machines without enough. The need comes from earlier Runs of the command, the Project's `memory` setting, or a default ([ADR 0045](0045-short-runs-skip-the-queue-and-memory-needs-come-from-the-log.md)).

When no Machine is left, the Chooser says to wait and lists why it skipped each Machine. The Run then waits in the Queue ([ADR 0042](0042-each-machine-keeps-a-queue-of-the-runs-waiting-for-it.md)), which adds a Machine with as many Runs as cores to the list above until the wait limit.

## Asking in parallel

The Sender asks every Machine at once, each over its shared SSH connection ([ADR 0028](0028-runs-share-one-ssh-connection-per-machine.md)), and waits at most 4 seconds. A Machine that hasn't answered by then counts as unreachable. If no Machine has answered with its state by then, the Sender takes the first that does. A cut network keeps a shared connection hanging until ssh's own keepalive gives up, about 2 minutes, so without the limit one lost Machine would delay every Run.

**A Machine that didn't answer the Run before gets 1 second.** A laptop that is asleep or away would otherwise cost every Run the full 4 seconds. The Sender records it in `silent/` under its state folder, one empty file for each Machine, and deletes the file as soon as the Machine answers, also when the answer comes after the limit. So a Machine that is back gets Runs again at once, and no Run is kept away for a fixed time as after a stalled copy ([ADR 0059](0059-a-run-whose-copy-fails-goes-elsewhere-and-the-sender-takes-it-when-nothing-else-is-reachable.md)).

In the log of one Sender for 12 days, 799 of 2,584 Runs waited for a laptop that didn't answer, 53 minutes in all. When it did answer, half of its answers came within 0.26 seconds and 98% within 1 second. A replay of that log gives:

| For a Machine that didn't answer | Time spent waiting | Runs it could have taken but didn't get |
| --- | --- | --- |
| Wait 4 seconds every time | 53 min | 0 |
| **Wait 1 second until it answers** | **14 min** | **1** |
| Wait half a second until it answers | 7 min | 9 |
| Don't ask for 5 minutes | 9 min | 26 |

A request that missed the limit keeps going in the background. When it is copying a new helper to the Machine, the copy finishes during the Run, and the next Run finds that Machine ready.

## Considered options

- **A CPU share from two readings of CPU time.** Rejected because each request would wait for the second reading, and a test build can't set a share with one fixed reading.
- **One score from CPU and memory together.** Rejected because no weighting is obviously right, and a reason that names free cores and free memory is easier to check by hand.
- **The helper reporting whether the Mirror is up to date.** Rejected because only the Sender knows the Checkout's files, and its sync record already holds what the Mirror has.
