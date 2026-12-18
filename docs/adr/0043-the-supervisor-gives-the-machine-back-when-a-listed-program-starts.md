# The supervisor gives the Machine back when a listed program starts

`not_while_running` ([ADR 0040](0040-availability-rules-are-machine-settings-that-the-chooser-applies.md)) keeps new Runs away while a listed program runs, but the Chooser reads it only when a Sender chooses. When the program starts while Runs are going, the person wants the Machine at once (stories 53 and 54). A Repeatable Run moves to another Machine, and any other Run finishes at low CPU and I/O priority, so no work is lost.

## Who notices

Each Run's supervisor ([ADR 0018](0018-runs-outlive-the-ssh-session.md)) checks every 2 seconds. It reads the Machine settings, and when `not_while_running` lists anything, the programs reading ([ADR 0020](0020-machine-readings-come-from-one-place.md)), matched as the Chooser matches them and with ibx's own Runs left out. A supervisor runs exactly as long as its Run, knows its own process group and whether its Run is Repeatable, and already ticks every second for the heartbeat, so the check needs no new process and no lock. Reading the settings each time means `ibx machine set` takes effect on Runs already going.

## A Repeatable Run

The Sender says in the start request that the Run is Repeatable ([ADR 0039](0039-a-lost-repeatable-run-starts-again-on-another-machine.md)), and the request is kept in the Run's folder, so a Run nobody is attached to is handled the same way. The supervisor stops the Run as `ibx stop` does and ends it with the ending `moved` and the program's name.

The Sender handles that result like a lost Repeatable Run: it never pulls the Run's files, records the copy in `lost/` and at once has the helper discard it, which deletes the Mirror, since the stopped attempt may have changed files there. If the Mirror is still in use the record stays and the discard happens on the next contact, as for a lost Run. The Sender then logs the attempt with `moved` set and starts the Run again with that Machine left out, under a new identifier whose log entry `repeats` the moved one. A Rejoin that finds a moved Run does the same. A Run on the Sender in the real Checkout has no Mirror to discard; it just starts again elsewhere.

## Any other Run

The supervisor renices the Run's process group to 19 and sets the idle I/O class for it, then does the same for each thread of every process under the supervisor, since the supervisor reaps orphans and a process may have left the group. It repeats this on every check while the program runs, so a process that forked between two checks is caught on the next one. The first time it also writes an `ibx: ` line to the Run's standard error naming the program, so the agent knows why the Run slowed down.

The Run stays at low priority after the program exits. A process without `CAP_SYS_NICE` can't lower a nice value again, and the person may start the program again a minute later.

## Considered options

- **The sampler, `ibx helper sample`, noticing.** Rejected because it runs only when a setting depends on idle, every 30 seconds, and would have to find and signal each Run's supervisor.
- **Stopping Runs that aren't Repeatable too.** Rejected because their work would be lost, and the agent would get exit code 122 for a Run that could have finished.
- **Pausing Runs with `SIGSTOP` until the program exits.** Rejected because a game can run for hours while the agent waits for the result, and a stopped process holds its memory all that time.
