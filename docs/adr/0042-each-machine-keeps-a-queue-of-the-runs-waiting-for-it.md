# Each Machine keeps a Queue of the Runs waiting for it

When the Chooser ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)) finds no Machine for a Run, the Run waits instead of failing. Several Senders may wait for one Machine, and no Sender sees another's Runs, so the order can only come from the Machines. Each helper keeps a Queue of the Runs waiting for it, first come first served, and a Run waits in the Queue of every Machine it could take once that Machine has room.

## When a Machine is full

A Machine is full when its unfinished Runs, reservations ([ADR 0036](0036-the-helper-reserves-room-when-the-sender-chooses-it.md)) and Runs waiting ahead in its Queue reach its Run limit, or its core count.

The load average doesn't make a Machine full, though it still ranks Machines ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)). It lags by up to a minute, so it can't tell a Run that just ended from one still going, and it counts work from outside ibx, which nothing tells ibx the end of. A Run waiting for such a Machine would go there after the wait limit anyway. The Availability Rules ([ADR 0040](0040-availability-rules-are-machine-settings-that-the-chooser-applies.md)) are how a person keeps Runs away from outside work, and the Run limit is how they say what a Machine can take. Counting Runs also makes the Queue the same on every Machine whatever else runs there, which container Machines in tests need, since they all see the host's load average.

## Waiting

The Chooser sorts every Machine it leaves out into one of three kinds:

- **full**, as above;
- **not now**: an Availability Rule, too little free memory, or a refused reservation;
- **never**: unreachable, can't run ibx, the wrong operating system or processor type, a failed Setup Script, Paused, less memory in all than the Run needs, or no permission for the Withheld Files and Project Secrets the Run needs ([ADR 0044](0044-project-secrets-ride-in-the-start-request-and-are-hidden-by-exact-value.md)).

The Run waits when at least one Machine is full or not now. When every Machine is never, waiting can't help, and the Run ends with 125 ([ADR 0010](0010-ibx-failures-exit-with-125.md)) as before. Paused counts as never because only a person ends it, and the agent would otherwise wait without end.

While it waits, the Sender asks every Machine for its state every 2 seconds, as for a new Run, and chooses again. It puts the Run in the Queue of each full Machine and takes it out of any Machine that is no longer full only. A Machine held back by a rule or memory gets no entry, since the Run might not be able to take its room when it comes.

## The Queue on the helper

Each entry is a file in `queue/` in the Machine's state folder, named for the Run, with the command, the Checkout, the Sender, the time it arrived and an order number. Its modification time is the last renewal, and the entry lapses 30 seconds after it, like a reservation, so a Sender that was killed doesn't hold the Queue. The helper changes entries under `start.lock`.

The order number is the arrival time in nanoseconds. A Run that is not in a Machine's Queue counts every entry as ahead of it, and a Run in it counts the entries with a lower number. The Runs ahead count as unfinished Runs, in the Sender's choice and when the helper decides whether to refuse a reservation. So when a Machine gets room, only the first Run in its Queue can take it, and a Run that arrives later goes behind the waiting ones even if it never waited. A successful reservation removes the Run's entry, and so does starting the Run.

A short Run skips the Queues and counts nothing ahead of it ([ADR 0045](0045-short-runs-skip-the-queue-and-memory-needs-come-from-the-log.md)).

A Run waits in several Queues at once and takes whichever Machine has room for it first. It leaves the others when it stops waiting. Each Machine orders its own Queue, and a Run first in one may be third in another.

## The wait limit and the status line

After the wait limit, the Chooser stops counting a Run for each core as full, and the Run goes to the least busy Machine that it may use: the one with the most free room as ADR 0035 counts it, which may be less than none. The Run limit, the Availability Rules and memory still apply. When they keep the Run from every Machine, it keeps waiting.

The wait limit is the Project setting `wait_limit` ([ADR 0012](0012-project-settings-in-ibx-toml.md)), 2 minutes by default. It belongs to the Project because whether a slow result beats a late one depends on the commands. Tests set a few seconds there.

While the Run waits, the Sender prints an `ibx: ` line on standard error when it starts waiting, whenever its best place in a Queue changes, and at least every 30 seconds. The line gives the place, the Machine of that Queue, what happens at the wait limit, and the Chooser's reason, which names why each Machine was left out. The log entry ([ADR 0017](0017-the-sender-logs-each-run-as-a-json-line.md)) records the time spent waiting as `queue_ms`, and its reason says that the Run waited and whether the wait limit sent it to a full Machine.

## Moving a Run

`ibx queue` lists the Queue of every Machine in the Pool, and `ibx queue move RUN POSITION` moves a Run to that place in each Queue that holds it. A move gives the Queue's order numbers out again in the new order, so a Run that arrives later still goes last. The dashboard calls `run.Queue` and `run.MoveInQueue` as these commands do.

## Considered options

- **One entry, on the Machine the Run will go to.** Rejected because the Run would have to guess which Machine frees up first, and would wait for a busy one while another got room.
- **A Queue on each Sender.** Rejected because Senders don't see each other's Runs, so two Senders would each send their first Run to the one free slot.
- **Refusing every reservation while the Queue isn't empty.** Rejected because a Machine with room for several Runs would take only the first and make the others wait one more round.
- **Waiting while every Machine is unreachable or Paused.** Rejected because nothing ibx can see ends either, and the agent would wait without a reason that changes.
- **Leaving the Queue on Ctrl-C.** Not done: the entry lapses within 30 seconds, and until then the Runs behind it wait.
