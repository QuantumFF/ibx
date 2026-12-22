# The Sender talks to the helper in frames over one SSH session

Each Run Part opens one SSH session to the Machine and starts `ibx helper` there. The Sender writes one line of JSON on the session's standard input: what it asks for (start a Run, attach to one, stop one, list them, read and change the Machine settings ([ADR 0034](0034-machine-settings-change-through-the-helper.md)), report the Machine's state to the Chooser ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)), reserve and release room for a Run ([ADR 0036](0036-the-helper-reserves-room-when-the-sender-chooses-it.md)), or discard a lost Run with its Mirror ([ADR 0039](0039-a-lost-repeatable-run-starts-again-on-another-machine.md))), the Run's identifier, the Part's number, the Sender's folder, the command, and the paths the helper needs to find the Mirror ([ADR 0011](0011-a-mirror-sits-at-the-checkouts-own-path.md)), and the Mirrors it should delete ([ADR 0021](0021-the-helper-deletes-old-mirrors.md)). The helper answers on standard output in frames. Each frame is one byte for its kind, four bytes for its length and the payload. The kinds are the start of the Run, the command's standard output, its standard error, the result as JSON, an error from the helper itself, and a heartbeat. [ADR 0018](0018-runs-outlive-the-ssh-session.md) says how a Run outlives the session. The helper's own standard error carries nothing in normal use, so the Sender keeps it only to explain a failure.

The result travels in a frame, not in the exit status of `ssh`, because `ssh` uses 255 for its own failures, and a command may exit with 255 too. A session that ends without a result frame is a lost connection, whatever `ssh` exited with. Standard output and standard error stay apart because each has its own frame kind.

A request and a result name the Run and the Part, so a Run split into Parts later needs no new format.

## Installing the helper

The helper is the `ibx` program built for the Machine's processor. Its file on the Machine is named after the first 16 hex digits of the SHA-256 of that program, in `.local/state/ibx/helpers` under the Machine's home folder (`ibx-dev` for a development build, as in [ADR 0008](0008-development-builds-have-their-own-folders.md)). Before a Run, one SSH command prints the Machine's system and processor and lists that folder. The same command touches the Sender's own helper file if it is there, which marks it as just used. If the file is missing, the Sender copies the program over SSH to a temporary name, checks that the copy has the program's size, and only then renames it. A dropped connection ends `cat` as if the file were complete, so without that check a cut-short copy would sit under the right name and never be replaced.

Because the name follows the content, the Sender always starts a helper built from the same source as itself. The two never need to agree on a protocol version. A Run under way keeps the file it started from when a newer helper arrives, and its folder records that file. A helper asked to attach to a Run that another helper file started hands the request to that file, so the output and its format come from the build that wrote them, whichever Sender asks.

When a helper starts a Run, it deletes the files in the helpers folder that no Run's folder names and that have not changed for an hour, which covers older helpers and copies left by an interrupted upload. The hour keeps a helper that another Sender has just installed or touched, and is about to start, from going between the two steps.

The Sender sends its own executable when the Machine's processor matches its own. It reads it from `/proc/self/exe` rather than by path, because an update can replace the file at that path while ibx runs ([ADR 0060](0060-ibx-updates-itself-from-the-edge-build-on-a-timer.md)). Read by path, the new build would be stored on the Machine under the old one's name. For another processor it looks for `ibx-linux-<arch>` beside its executable, which `scripts/check` builds into `bin/`, and then for the `.previous` copy that an update leaves. It sends one only if Go's build information names the same commit as its own, so an ibx that was running when an update replaced both files still sends a helper of its own build, or says that there is none. Builds set `CGO_ENABLED=0`, because a program linked against glibc doesn't start on a Machine with musl, such as Alpine.

## Commands for any login shell

`ssh` hands its command to the Machine user's login shell, which may be fish. Every script the Sender sends is encoded in base64 and run as `sh -c 'eval "$(echo <base64> | base64 -d)"'`. Bash, zsh and fish all read that line the same way. The Bash version did the same.

## Considered options

- **Exit status of `ssh` as the result.** Rejected because it can't tell an `ssh` failure from a command that exits with 255.
- **JSON lines for output.** Rejected because every chunk of output would need escaping or base64, and test suites print a lot.
- **A helper named after the ibx version.** Rejected because development builds all carry the version `dev`, so a changed helper would not replace the old one.
