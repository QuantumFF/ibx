# A Run whose copy fails goes elsewhere, and the Sender takes it when nothing else is reachable

When copying the Checkout to the chosen Machine fails, the command hasn't started, so sending the Run to another Machine can't run it twice. ibx does that for every Run, Repeatable or not, unlike a lost Run ([ADR 0039](0039-a-lost-repeatable-run-starts-again-on-another-machine.md)).

Before this, the failed copy ended `ibx run` with 125 and left the decision to the agent. In the log of one Sender, 8 failed copies to one Machine led agents to keep about 190 later commands local with `IBX_LOCAL`, some of them after the Machine was completing Runs again. An agent can't tell when a Machine is back. ibx asks the Pool for each Run, so it can.

## A failed copy

A copy that fails quickly is tried once more on the same Machine. If the second works, the Run's logged reason keeps the first one's error. A copy that took longer than a quarter of the limit after which a Machine counts as lost isn't tried again there: a stalled connection takes minutes to fail, as all 8 above did, and a second try would double the wait.

ibx then logs the attempt with its error, as for a lost one, and leaves that Machine out for the rest of the Run by handing the Chooser its state as unreachable, with the copy's error as the reason. The Machine stays in the list, so the log says why it was skipped. Only an error from talking to the Machine counts. One on the Sender's side, such as a file rsync can't read, no rsync at all, or Ctrl-C during the copy, ends the Run as before, since it would fail for every Machine or a person meant it. rsync exits 20 when a signal stops it on either side, so ibx reads its message: `at rsync.c` with `[sender=` comes from the Sender's own signal handler, and any other file means the Machine's rsync was stopped, such as by a shutdown.

## The Sender as the last one left

`only_when_idle` on the Sender ([ADR 0040](0040-availability-rules-are-machine-settings-that-the-chooser-applies.md)) would make such a Run wait until the person has left the computer alone for 10 minutes. The agent would sooner run the command there itself, outside every limit. So the Chooser sets that rule aside on the Sender while every other Machine in the Pool is unreachable. Paused, the Run limit, memory and the other Availability Rules still hold. A Pool with only the Sender keeps the rule, because nothing is missing from it. A Machine that a Repeatable Run just moved off ([ADR 0043](0043-the-supervisor-gives-the-machine-back-when-a-listed-program-starts.md)) counts as reachable.

When a copy has failed and another rule or too little memory keeps the Run off every Machine left, the Run ends with 125 and those reasons, as it did before. Waiting would hold the agent until someone plugs in a laptop, while the Machine left out may be back in seconds. A Run that has already waited ends this way only past the wait limit, so a moment of low memory before then doesn't end it.

A Machine that misses the 4-second limit for an answer ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)) is often only slow, so the rule is set aside only when the Pool gives the same answer twice in a row.

`ibx run` prints one line when the Run goes to the Sender this way, because the hook has already told the agent that the command ran in a Mirror. A sandboxed call is handed back instead ([ADR 0037](0037-the-sender-runs-its-own-helper-without-ssh-in-the-real-checkout.md#sandboxed-agents)).

## Considered options

- **Telling the agent to try ibx again.** Rejected as the main answer because it costs tokens on every command, costs a failed call each time the Machine is still away, and works only if the agent follows it. The hook still says it in one sentence for other reasons ([ADR 0025](0025-routing-reads-the-command-as-shell.md#keeping-one-command-local)).
- **Setting every Availability Rule aside.** Rejected because the others protect the battery and programs the person listed by name.
- **Remembering a failed copy for later Runs.** Not done: each Run tries the Machine again, so work returns to it at once, and a Machine that answers but stalls on every copy costs each Run up to the 2-minute limit.

## Consequences

- A heavy Run can land on a computer in use. The Sender's default `low_priority` ([ADR 0040](0040-availability-rules-are-machine-settings-that-the-chooser-applies.md#the-senders-defaults)) keeps it at nice 19, unless the person changed that setting.
- A Machine left out after a failed copy or lost contact isn't asked again while the same Run waits in another Machine's Queue.
