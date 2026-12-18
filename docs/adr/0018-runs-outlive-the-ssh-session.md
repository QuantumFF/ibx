# A Run outlives the SSH session that started it

The helper that answers a start request starts a supervisor, `ibx helper supervise`, in a new session with `setsid`, and then serves the Run's output like any later attach. The supervisor starts the command in its own process group, writes the command's output to a file in the same frames the Sender reads ([ADR 0009](0009-the-sender-talks-to-the-helper-in-frames.md)), and writes the result frame last. A dropped connection ends only the helper that served it. The supervisor and the Run carry on.

## A Run's folder on the Machine

Each Part of a Run has a folder at `runs/<run>/<part>` under ibx's state folder on the Machine (`.local/state/ibx-dev` for a development build, as in [ADR 0008](0008-development-builds-have-their-own-folders.md)). It holds the request, the output, the supervisor's process ID, a lock file and a heartbeat file. The supervisor holds the lock for as long as it lives, so a helper can tell a supervisor that ended without a result, as after a restart, from one still at work. Anything that needs a Run later, such as Rejoin, a helper update or a lost Machine, finds it by the Run's identifier alone.

Attaching names the Run and a byte offset into the output, and the helper sends the frames from there. The Sender counts the bytes of the frames it has read, so after a dropped connection it attaches again from where it stopped and nothing is repeated or missed. Rejoin starts at offset 0 and gets the output from the start.

## Telling a dropped connection from a quiet command

A cut network often leaves both ends of an SSH connection waiting, and a test suite may print nothing for minutes. So both sides send a heartbeat every 5 seconds: the Sender a newline on the session's input, the helper an empty heartbeat frame, which is not stored in the output file. A side that hears nothing for 20 seconds gives up the session. The Sender then attaches again once a second, until it has heard nothing from the Machine for 2 minutes. The Machine then counts as lost, and [ADR 0039](0039-a-lost-repeatable-run-starts-again-on-another-machine.md) says what happens to the Run.

## The unattended limit

While a helper serves a Run and hears from the Sender, it touches the heartbeat file once a second. The supervisor stops the Run when the file is older than the unattended limit, 5 minutes by default. The limit is a Machine setting, `unattended_limit` in `settings.toml` in the state folder on the Machine, as [ADR 0005](0005-machines-keep-their-own-settings.md) places Machine settings. After a cut network the limit starts only once the helper has given up the session, so it runs up to 20 seconds late.

A finished Run's folder stays for the same limit after the last heartbeat, so a Sender that returns can still read the result. Then the supervisor deletes it and exits.

## Stopping everything a Run started

The supervisor makes itself the child subreaper of its processes, so a process that leaves the Run's process group, for example with `setsid` or a double fork as browsers and servers do, still has the supervisor as an ancestor. Stopping a Run sends a signal to the process group and to every descendant the supervisor finds in `/proc`, and `SIGKILL` to whatever is left after 5 seconds. When the command ends by itself, the supervisor stops whatever it left behind in the same way, as the Bash version did when its SSH session closed. A Run's output ends only when every process that holds it has gone.

`ibx stop` sends `SIGTERM`. Ctrl-C sends `SIGINT`, as it would locally, so the command's exit code is what a person expects. The Sender runs `ssh` in its own session, so a Ctrl-C in the terminal reaches ibx alone, and ibx asks the Machine to stop the Run. Ctrl-C counts only when standard input is a terminal; any other signal or ending of ibx is a disconnection, because ibx can't tell an agent's time limit from a cancellation.

`ibx stop` asks every Machine in the Pool, because the Sender keeps no record of where a Run went. `ibx runs` lists the Runs each Machine holds.

## Considered options

- **`nohup` or `setsid` with output in plain files, one for each stream.** Rejected because the order of standard output and standard error would be lost, and attaching would need a second format.
- **A cgroup for each Run.** It would catch every process exactly, but it needs systemd's delegation or root, which a rented Machine may not give.
- **The process group alone.** Rejected because test runners start browsers and servers that make their own groups.

## Consequences

- The supervisor rewrites paths in the output ([ADR 0011](0011-a-mirror-sits-at-the-checkouts-own-path.md)) before it stores the output, so an attach from any offset, after a reconnect too, replays the Sender's paths.
- A Machine where systemd-logind kills a user's processes at logout (`KillUserProcesses=yes`) kills Runs when their SSH session ends. Most distributions leave that off.
- The supervisor runs from the helper file it started from, so it keeps running when a newer helper arrives.
