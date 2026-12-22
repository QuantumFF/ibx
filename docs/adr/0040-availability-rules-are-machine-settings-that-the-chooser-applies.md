# Availability Rules are Machine settings that the Chooser applies

Availability Rules keep Runs away from a computer someone is using. Each rule is a field of the Machine's settings ([ADR 0034](0034-machine-settings-change-through-the-helper.md)), so it lives on the Machine, every Sender sees the same rules, and `ibx machine set` changes them. The Run limit was already one.

## The rules

- `only_when_idle`: no Runs while the Machine is in use. The Sender sets it aside while no other Machine is reachable ([ADR 0057](0057-a-run-whose-copy-fails-goes-elsewhere-and-the-sender-takes-it-when-nothing-else-is-reachable.md)).
- `only_when_plugged_in`: no Runs while it runs on battery. It is on by default, and a Machine without a battery counts as plugged in ([ADR 0020](0020-machine-readings-come-from-one-place.md)), so by default only laptops are affected.
- `not_while_running`: a list of program names. No Runs while one of them runs outside ibx's own Runs. A name is compared with the kernel's process name, which is cut to 15 characters, so a longer name matches its first 15 characters.
- `only_when_others_are_full`: the Machine takes a Run only when no other Machine that could take it has a free core.
- `low_priority`: the Run's processes start at nice 19 and in the idle I/O class.

The last two take `always`, `never` or `while in use`, because the Sender's default applies them only while in use and lets it count as an equal once idle (story 48). The first three are on or off, since `only_when_idle` already means "while in use".

## Where each rule is applied

The helper's report carries the facts: whether the Machine is in use, its power, and which listed programs run. The Chooser ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)) leaves out a Machine that breaks one of the first three rules, with a reason that names the rule's setting, so the Run log says which rule kept a Run away. `only_when_others_are_full` is an ordering rule. Such a Machine is dropped from the choice while another candidate has at least one free core, and otherwise loses a close call to a Machine without the rule.

The helper doesn't refuse a reservation or a start for breaking a rule. A rule changes with readings from one moment to the next, and the Chooser already acted on a report taken a moment before. Paused and the Run limit stay the only refusals.

The supervisor applies `low_priority` when it starts the Run. It lowers the nice value and I/O priority of its own thread, locked to that thread, and starts the Run from it, so the Run's first process inherits both and no child starts before they apply. A Run keeps the priority it started with, unless a listed program starts while it runs ([ADR 0043](0043-the-supervisor-gives-the-machine-back-when-a-listed-program-starts.md)).

## The Sender's defaults

A request from the Sender's own helper ([ADR 0037](0037-the-sender-runs-its-own-helper-without-ssh-in-the-real-checkout.md)) says so, and the helper then writes an empty `sender` file in its state folder. A helper with that file defaults `only_when_others_are_full` and `low_priority` to `while in use`. The mark is on the Machine, not in the request, so another Sender that has this computer in its Pool sees the same defaults. A setting a person changed is in `settings.toml` and wins over the default.

## Idle

A Machine is idle after 10 minutes below 10% of its total CPU time, not counting ibx's own Runs. Until then it is in use.

The helper keeps the samples in `cpu-samples.json` in its state folder: the time, the CPU busy and total counters, and the CPU time of each supervisor's process tree. It adds a sample on every report and when a supervisor of a Run that may be low priority starts, and keeps those from the last 12 minutes. The Machine is idle when one sample is at least 10 minutes old and every interval since it was below 10% busy once the Runs' CPU time is subtracted. An interval longer than 2 minutes makes the Machine in use, because a short burst of work inside a long interval would average away.

Reports come only when Senders choose, so a helper whose settings depend on idle (`only_when_idle`, or a rule set to `while in use`) starts a sampler, `ibx helper sample`, which adds a sample every 30 seconds. One runs at a time, held by a lock on `sampler.lock`. Each report touches that file, and the sampler stops 15 minutes after the last report, or when the state folder is gone, so a Machine nobody sends to runs no background process. The helper starts the sampler when it answers a report or starts a Run, never from a supervisor: a supervisor adopts orphans, so a sampler it started would stay in the Run's process tree, be stopped when the Run ends, and count in the Run's memory and CPU time.

The CPU time of ibx's Runs is the user, system and reaped-children time of every process under a running supervisor, read from each process's `stat` as part of the programs reading. Since the supervisor reaps orphans ([ADR 0018](0018-runs-outlive-the-ssh-session.md)), a process that ended already counts in its parent's reaped-children time, and the sum only grows while the supervisor lives. Samples keep it per supervisor, so a supervisor that exits between two samples doesn't make the next interval look busy.

## Considered options

- **A CPU share from the load average.** Rejected because the load average counts ibx's own Runs, and the share over 10 minutes needs the window anyway.
- **Sampling only on reports.** Rejected because a Machine asked once an hour would look idle after any quiet hour that hid a busy minute.
- **The helper refusing a start against a rule.** Rejected for the reason above: the Chooser and the helper would disagree whenever a reading changed in between, and the Sender would choose again for nothing.
- **Renicing the Run's process group after it starts.** Rejected because the Run's first process can fork before the change reaches it.
