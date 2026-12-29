# A Run whose copy fails goes elsewhere, and the Sender takes it when nothing else is reachable

When copying the Checkout to the chosen Machine fails, the command hasn't started, so sending the Run to another Machine can't run it twice. ibx does that for every Run, Repeatable or not, unlike a lost Run ([ADR 0039](0039-a-lost-repeatable-run-starts-again-on-another-machine.md)).

Before this, the failed copy ended `ibx run` with 125 and left the decision to the agent. In the log of one Sender, 8 failed copies to one Machine led agents to keep about 190 later commands local with `IBX_LOCAL`, some of them after the Machine was completing Runs again. An agent can't tell when a Machine is back. ibx asks the Pool for each Run, so it can.

## A failed copy

A copy that fails quickly is tried once more on the same Machine. If the second works, the Run's logged reason keeps the first one's error. A copy that stalled isn't tried again there: it takes minutes to fail, as all 8 above did, and a second try would double the wait.

A copy counts as stalled when it failed after more than a quarter of the limit after which a Machine counts as lost. The time decides, not rsync's exit code: the stalls in that log ended with 12 and 255, and none with rsync's own timeout code, 30. The time starts once the copy has the lock on its Mirror's sync record, because waiting on the Sender for another sync of the same Mirror ([ADR 0019](0019-files-come-back-by-comparing-with-the-last-sync.md)) says nothing about the Machine.

ibx then logs the attempt with its error, as for a lost one, and leaves that Machine out for the rest of the Run by handing the Chooser its state as unreachable, with the copy's error as the reason. The Machine stays in the list, so the log says why it was skipped. Only an error from talking to the Machine counts. One on the Sender's side, such as a file rsync can't read, no rsync at all, or Ctrl-C during the copy, ends the Run as before, since it would fail for every Machine or a person meant it. rsync exits 20 when a signal stops it on either side, so ibx reads its message: `at rsync.c` with `[sender=` comes from the Sender's own signal handler, and any other line means the Machine's rsync was stopped, such as by a shutdown.

## After a stalled copy

A Machine can answer the Chooser while every copy to it stalls, and each Run would then lose up to 2 minutes finding that out. So the Sender records a stalled copy in `stalls/` under its state folder, one file for each Machine, and for 5 minutes hands the Chooser that Machine as unreachable, with the copy's error as the reason. `ibx status` and the dashboard give the same reason. A copy that failed quickly leaves no record, since trying it again costs little.

- The record is per Machine. In the log of one Sender, a copy for one Project stalled 5 seconds after a copy for another Project had, which a record per Checkout would not have prevented. The price is that a problem with one Mirror keeps every Project away for those minutes.
- Replaying the 106 Runs of that log, 5 minutes avoids 5 of its 10 stalled copies and keeps 6 working Runs away. 3 minutes avoids 4 and keeps 2 away, and 10 minutes avoids 6 and keeps 7 away. A stall costs the agent at least 2 minutes, while a Run kept away usually only runs somewhere else.
- The Machine counts as unreachable for the next section too. In a Pool of the Sender and one other Machine, Runs would otherwise wait out the 5 minutes, longer than the stall that the record avoids.
- The Sender writes the record before it gives up the Run's reservation, so a Run waiting for that place doesn't take it and stall as well. A waiting Run reads the record each time it asks the Pool, so it notices when the period ends, once more when the answers are in, and again after its own reservation succeeds, which it gives up if the Machine is left out by then. Whatever the freed place made possible comes after the record, so one of those looks finds it.
- Nothing clears the record early except removing the Machine. A later copy that works doesn't, because one with nothing to send can work while larger ones stall.
- The period is measured with the Sender's readings ([ADR 0020](0020-machine-readings-come-from-one-place.md)), so a test can pass the time. A record from the future, after the clock went back, doesn't count.

## The Sender as the last one left

`only_when_idle` on the Sender ([ADR 0040](0040-availability-rules-are-machine-settings-that-the-chooser-applies.md)) would make such a Run wait until the person has left the computer alone for 10 minutes. The agent would sooner run the command there itself, outside every limit. So the Chooser sets that rule aside on the Sender while every other Machine in the Pool is unreachable. Paused, the Run limit, memory and the other Availability Rules still hold. A Pool with only the Sender keeps the rule, because nothing is missing from it. A Machine that a Repeatable Run just moved off ([ADR 0043](0043-the-supervisor-gives-the-machine-back-when-a-listed-program-starts.md)) counts as reachable.

When a copy has failed and another rule or too little memory keeps the Run off every Machine left, the Run ends with 125 and those reasons, as it did before. Waiting would hold the agent until someone plugs in a laptop, while the Machine left out may be back in seconds. A Run that has already waited ends this way only past the wait limit, so a moment of low memory before then doesn't end it.

A Machine that misses the 4-second limit for an answer ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)) is often only slow, so the rule is set aside only when the Pool gives the same answer twice in a row. The second time ibx waits 1 second for it.

`ibx run` prints one line when the Run goes to the Sender this way, because the hook has already told the agent that the command ran in a Mirror. A sandboxed call is handed back instead ([ADR 0037](0037-the-sender-runs-its-own-helper-without-ssh-in-the-real-checkout.md#sandboxed-agents)).

## Considered options

- **Telling the agent to try ibx again.** Rejected as the main answer because it costs tokens on every command, costs a failed call each time the Machine is still away, and works only if the agent follows it. The hook still says it in one sentence for other reasons ([ADR 0025](0025-routing-reads-the-command-as-shell.md#keeping-one-command-local)).
- **Setting every Availability Rule aside.** Rejected because the others protect the battery and programs the person listed by name.
- **Trying the Machine again on every Run.** This was the first version. Work returned to the Machine at once, but one that answered and stalled on every copy cost each Run up to the 2-minute limit.

## Consequences

- A Machine that recovers right after a stalled copy gets no Runs from that Sender until the 5 minutes are over. Other Senders have their own records.
- While the only Machine that could take a Run is left out, for example with the Sender Paused, every Run ends at once with 125 and says until when. Before, each one tried the copy again and ended the same way if it stalled.
- A heavy Run can land on a computer in use. The Sender's default `low_priority` ([ADR 0040](0040-availability-rules-are-machine-settings-that-the-chooser-applies.md#the-senders-defaults)) keeps it at nice 19, unless the person changed that setting.
- A Machine left out after a failed copy or lost contact isn't asked again while the same Run waits in another Machine's Queue.
