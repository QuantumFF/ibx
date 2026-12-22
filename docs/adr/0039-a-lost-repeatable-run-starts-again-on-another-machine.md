# A lost Repeatable Run starts again on another Machine, and the lost copy is discarded

A Machine counts as lost when the Sender has heard nothing from it for 2 minutes while it follows a Run ([ADR 0018](0018-runs-outlive-the-ssh-session.md)). The Run may be done, half done or still going there; the Sender can't tell. What happens next depends on whether the command is Repeatable.

## Which commands are Repeatable

A command is Repeatable when the Project settings ([ADR 0012](0012-project-settings-in-ibx-toml.md)) say `repeatable = true` for the longest `[commands."<cmd>"]` key whose words start the command, so `pnpm test --filter shop` takes the setting of `pnpm test` unless `pnpm test --filter` has its own. A command with any shell operator, substitution, redirection or second line is never Repeatable, because the setting speaks for one command and `pnpm test && deploy` is more than that. Getting this wrong runs a command twice, so the rule leans towards no.

## A Repeatable Run

The Sender logs the lost attempt, then asks the Chooser for another Machine ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)) with the lost one left out as unreachable ([ADR 0059](0059-a-run-whose-copy-fails-goes-elsewhere-and-the-sender-takes-it-when-nothing-else-is-reachable.md)), and starts the Run there under a new identifier, with a fresh push. The agent gets that attempt's output, exit code and files as from any Run. Output that the lost attempt had already streamed stays where it is, since it has already reached the agent. An `ibx: ` line says the Run starts again, and another names the Machine it went to, so the agent can see where one attempt ends.

The log ([ADR 0017](0017-the-sender-logs-each-run-as-a-json-line.md)) has one entry for each attempt. The lost one has `lost` set and the error; the next has `repeats`, naming the lost Run.

If no other Machine can take the Run, it waits in the Queue or ends with 125 ([ADR 0042](0042-each-machine-keeps-a-queue-of-the-runs-waiting-for-it.md)), as any Run does.

## A Run that isn't Repeatable

The Sender ends with exit code 122 ([ADR 0010](0010-ibx-failures-exit-with-125.md)) and an `ibx: ` message that the Run may have partly finished on that Machine, and that none of its files came back. The agent or its person decides whether to send it again. Its log entry has `lost` set.

## The lost copy

Either way, the Sender abandons the lost copy. It deletes the Rejoin record ([ADR 0027](0027-rejoin-finds-the-run-through-a-record-on-the-sender.md)), so the same command later starts a fresh Run, and writes a record in `lost/` under its state folder with the Run, the Machine and the Mirror.

When the Sender next reaches that Machine, before it reads the Machine's state for the Chooser or Rejoins a Run there, it asks the helper to discard each lost Run. The helper stops the Run and everything it started, as `ibx stop` does, deletes the Run's folder, and deletes the Mirror unless something else is using it ([ADR 0021](0021-the-helper-deletes-old-mirrors.md)). The Sender then forgets its sync record and its note of having sent that Mirror, and deletes the `lost/` record. The next Run there copies the Mirror in full.

The Mirror goes because files come back by comparing the Mirror with the last sync ([ADR 0019](0019-files-come-back-by-comparing-with-the-last-sync.md)), without knowing which Run changed them. Anything the lost copy wrote would otherwise come back with the next Run on that Mirror, though the agent already has the result of the other attempt. A full copy is the cost of a lost Machine, which is rare.

If the Mirror is still in use, the record stays and the Sender tries again on the next contact. Until then that Machine takes no Run of the same Checkout, and no Rejoin there of one, since those would bring the lost copy's files back.

## Tests

The 2 minutes are too long for a test. A test build ([ADR 0020](0020-machine-readings-come-from-one-place.md)) reads `IBX_TEST_LOST_AFTER` on the Sender, a Go duration, and uses it instead. The limit lives on the Sender, so an environment variable reaches it, unlike the readings on a Machine. A session also gives up after that limit when it is shorter than the usual 20 seconds of silence, so a test with a 10-second limit loses a paused container Machine in about 10 seconds. A build without the tag has no code that reads the variable.

## Considered options

- **Keeping the lost copy and taking whichever result comes first.** Rejected because a lost Machine may come back only after minutes, and two copies of one Run both writing files would leave the Checkout with a mix of the two.
- **Stopping the lost copy but keeping the Mirror, and leaving out of the next pull whatever it changed.** Rejected because nothing records which Run changed a file, so a later Run's own changes to the same files would be lost too.
- **Exit code 125 for a lost Run that isn't Repeatable, as before.** Rejected because 125 says ibx failed and the command didn't run, and here it may have run in part.

## Consequences

- A lost Run's copy runs until the Sender reaches its Machine again or the unattended limit stops it ([ADR 0018](0018-runs-outlive-the-ssh-session.md)), whichever comes first.
- A Rejoin whose Machine is lost is handled the same way, since the Sender can't tell it from a fresh Run that is lost.
