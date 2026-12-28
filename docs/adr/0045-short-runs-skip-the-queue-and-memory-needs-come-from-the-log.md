# Short Runs skip the Queue, and memory needs come from the log

A type check that takes three seconds shouldn't wait minutes behind test suites. Before choosing, the Sender reads the earlier Runs of the same command in the same Project from its log ([ADR 0017](0017-the-sender-logs-each-run-as-a-json-line.md)). From them it decides whether the Run is short and how much memory it needs, and passes both to the Chooser ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)) as `chooser.Needs`.

## Which Runs are short

A Run is short when its command's settings say `short = true` ([ADR 0012](0012-project-settings-in-ibx-toml.md)), found with `settings.ForCommand` as for `repeatable`, or when its earlier Runs usually took under 10 seconds. "Usually" means the median command time (`command_ms`) of the last 5 earlier Runs is under 10 seconds, and it takes at least 3 earlier Runs to say so. The median ignores one slow Run caused by a cold cache or a busy Machine, and 3 Runs keep one lucky Run from marking a command short.

An earlier Run counts when it reached a Machine and ended there: it has an exit code and a command time, and no `error`, `lost`, `moved` or `rejoined`. A Rejoin's command time covers only the part it waited for. The same rule picks the Runs for the memory need.

## What skipping the Queue means

A short Run:

- counts no Runs as waiting ahead of it in any Queue ([ADR 0042](0042-each-machine-keeps-a-queue-of-the-runs-waiting-for-it.md)), in the Sender's choice and in the helper's reservation check, which the reservation request marks with `short`;
- isn't held back by a Machine having as many Runs as cores, as if it were past the wait limit;
- still keeps to the Run limit, the Availability Rules, Paused and memory;
- never joins a Queue. When those rules keep it from every Machine, it waits outside the Queues and takes the first room any Machine has.

Running past one Run per core costs little for a command that takes seconds, and that is the case the story is about: Machines full of test suites. The Run limit is a person's explicit cap on a Machine, so a short Run doesn't break it. Joining a Queue would make every Run behind the short one count it as ahead, though the short Run itself ignores the Queue, so it stays out.

The log entry's reason starts by saying the Run was short and why.

## Memory

The supervisor records the peak memory of the Run's processes and returns it in the Run's result. The Sender logs it as `peak_memory`, in bytes. The supervisor adds up the proportional memory (`Pss` in `/proc/<pid>/smaps_rollup`) of every process below it once a second and keeps the largest sum, and at the end takes the larger of that and the largest resident size of any process it reaped (`getrusage(RUSAGE_CHILDREN)`), which catches a Run shorter than a second. The supervisor is the subreaper of the Run's processes ([ADR 0018](0018-runs-outlive-the-ssh-session.md)), so it reaps every one of them.

Proportional memory divides each shared page among the processes that map it, so a page counts once in the sum. Resident memory counts it once per process, which made a browser's processes look far larger than the memory they took and kept the next Run of the same command waiting for memory it didn't need. A process that made itself undumpable, as some of Chromium's do, refuses the read, and so does a kernel older than 4.14. The supervisor then uses the process's resident memory, because counting too much costs a wait and counting nothing could fill the Machine.

A Run's memory need is the largest `peak_memory` of the last 5 earlier Runs, then the Project's `memory` setting, then a default in the Chooser: 1 GiB, or half the Machine's memory if that is less. The largest, not the median, because running out of memory costs more than waiting. Half of a small Machine's memory keeps the default from shutting out a Machine with 1 GiB in all, which a fixed 1 GiB would leave out for good.

Reading the log costs little: the reader looks for the command's JSON text in each line before decoding it, so the 16 MiB at most that the log holds is scanned, not decoded.

## Considered options

- **A cgroup per Run for its memory.** Exact, but needs systemd or a writable cgroup tree on every Machine, which ibx can't count on.
- **A short Run putting itself first in each Queue.** Rejected because it would still wait for a Run to end on a full Machine, which is the wait the story wants to skip.
- **A short Run ignoring the Run limit.** Rejected because the Run limit is what a person sets to say what a Machine can take.
- **The mean of earlier command times.** Rejected because one Run that hung for minutes would make a type check wait in the Queue for the next 5 Runs.
