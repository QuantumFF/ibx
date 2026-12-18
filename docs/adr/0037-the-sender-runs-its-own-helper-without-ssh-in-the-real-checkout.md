# The Sender runs its own helper without SSH, in the real Checkout

The Sender is a Machine in every Pool, without `ibx machine add`. `machine.Pool` in `internal/machine` returns the added Machines and then the Sender, so the Chooser, `ibx runs`, `ibx stop` and `ibx machine settings|pause|resume|set` all see it. Its name is the computer's hostname, the same name the Run log gives as the Sender ([ADR 0017](0017-the-sender-logs-each-run-as-a-json-line.md)). An added Machine with that name is left out, because it would be the Sender twice. `ibx machine remove` refuses the Sender and points to `ibx machine pause`.

## The same helper, started without SSH

`remote.Machine` with `Here` set runs a script with `sh -c` in the home folder instead of through `ssh`, and has no shared connection to close. Everything above that is unchanged: ibx copies its helper into the helpers folder and talks to it in frames ([ADR 0009](0009-the-sender-talks-to-the-helper-in-frames.md)), and the helper's supervisor holds the Run ([ADR 0018](0018-runs-outlive-the-ssh-session.md)). So reports, settings, the Run limit, Paused, stopping, Ctrl-C, Rejoin and the unattended limit work on the Sender as they do elsewhere, and an ibx update leaves a Run under way alone.

The helper keeps its state in the same folder under the home folder that a helper reached over SSH uses. Another Sender that has this computer in its Pool reaches that helper, so its report counts this Sender's own Runs, and the two share the computer fairly (story 45).

## The real Checkout

A Run on the Sender starts in the Checkout's own folder. The helper request says `in_place`, and the supervisor then holds no Mirror, rewrites no paths, writes no `.git` file and deletes no Mirrors. The Sender makes no Mirror, copies nothing and brings nothing back, because the Run's changes are already in the Checkout. Withheld Files are there too, so no permission is needed.

Rejoin still compares the Checkout's files with those at the start ([ADR 0027](0027-rejoin-finds-the-run-through-a-record-on-the-sender.md)). A Run on the Sender that changes a file the fingerprint covers, such as a formatter, can't be Rejoined: the same command then starts a fresh Run. The fingerprint reads every file each time, because the Sender keeps no sync record for itself.

For the Chooser the Sender's Mirror is always up to date ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)).

## Sandboxed agents

A call with `--sandboxed` never runs on the Sender ([ADR 0032](0032-codex-runs-ibx-outside-its-sandbox-and-gets-sender-commands-back.md)). When the Chooser picks the Sender for one, `ibx run` hands the command back with an `IBX_LOCAL` reason, so the agent runs it in its sandbox. Such a call doesn't Rejoin a Run on the Sender either; it chooses again.

## Tests

End-to-end tests run on one computer, so every test Sender is a Machine with the host's real load, and the Chooser could send a test's Run to it instead of the container the test is about. `harness.Sender.AddMachine` therefore Pauses the Sender first, through `ibx machine pause`, and tests of a Sender without containers use `harness.Sender.Pause` when they need an empty Pool.

## Considered options

- **Running the command directly in `ibx run`, without the helper.** Rejected because Rejoin, `ibx stop`, the unattended limit, the Run limit and other Senders' reports would each need a second version for the Sender.
- **`ssh localhost`.** Rejected because it needs an SSH server and a key for the computer itself, which most laptops don't have.
- **A Mirror on the Sender.** Rejected because it copies the Checkout for nothing (story 47).
- **The Sender first in the Pool.** It comes last, so a close call goes to an added Machine; the Availability Rules that keep the Sender for its person come with story 48.
