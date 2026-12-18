# `sudo` commands wait for approval, and the password reaches `sudo` through askpass

Story 83 lets a Setup Script use `sudo` after a person approves each command's exact text. [ADR 0006](0006-sudo-passwords-in-the-keyring.md) keeps the password in the keyring by default. This records how the approval, the keyring and the password's path to the Machine fit together.

## Approvals

The Sender parses each Setup Script as shell, as Routing does ([ADR 0025](0025-routing-reads-the-command-as-shell.md)), and takes the exact source text of every statement whose command is `sudo`, redirections and here-documents included, since those decide what runs as root. A command counts as `sudo` when its first word, quoted or not, names a file called `sudo` (`/usr/bin/sudo` too), or when `command`, `exec` or `env` runs one, after their options and, for `env`, its variable assignments. A path or one of those prefixes bypasses the prelude's `sudo` function below, so such a command gets no password; it still waits for approval, since on a Machine with `NOPASSWD` or a cached credential it would run as root. A statement such as `cmd=sudo; $cmd rm` isn't found, so its `sudo` gets no password and fails without a terminal. A script that doesn't parse doesn't run: ibx can't tell which of its commands use `sudo`, so the Run exits with 125 and asks for a fixed script.

Before a script with `sudo` runs on a Machine, every one of its commands must be approved for that Machine or for every Machine. Otherwise the Sender adds each unapproved command to a waiting list in `sudo.json` in its state folder, and the Run exits with 125 naming the approvals. `ibx approvals` lists them from that file, whatever folder it runs in, because a `sudo` approval belongs to a Machine rather than a Checkout ([ADR 0024](0024-a-person-approves-project-settings-in-a-terminal.md)). `ibx approve` offers `y` for this Machine and `a` for every Machine, later ones included (story 85). The approval names the text, so a changed command waits again, and an unchanged one never asks twice, even after the script around it changes.

## The password

Right after an approval, and before a Run that needs it, ibx asks the Machine whether `sudo` wants a password (`sudo -n true`). A Machine with `NOPASSWD` gets none. Otherwise ibx takes it from the keyring, or asks in the terminal when there is one. The prompt checks the password on the Machine with `sudo -S -v` before saving it, so a typo isn't kept. `ibx sudo password MACHINE` asks again, and `ibx sudo forget MACHINE` deletes it (story 87). A Run with no terminal and no saved password fails with 125 and says what the person can do; it never asks an agent.

The keyring is the Secret Service on the session bus, through `zalando/go-keyring`, in `internal/keyring`. That package knows nothing about `sudo`: it stores named secrets under a service name (`ibx` or `ibx-dev`, as for folders in [ADR 0008](0008-development-builds-have-their-own-folders.md), plus what the secret is for), so Project Secrets can use it too. With no session bus, a Secret Service error, or a keyring that stays locked past 30 seconds, it reports the keyring as unusable, and ibx asks each time and never writes the secret anywhere else (story 90). It doesn't start a session bus when none is set, as the library would through `dbus-launch`.

## How the password reaches `sudo`

The password rides in the start request on the helper's standard input over SSH, never in an argument. The helper doesn't write it into the Run's request file; it hands it to the supervisor through a pipe, and the supervisor hands it to the script's `bash` through another pipe on descriptor 3. A prelude that ibx adds to any script with `sudo` reads it into an unexported shell variable, closes the descriptor, and defines `sudo` as a function that runs `sudo -k -A` with the password in its environment for that call only. With a command, `-k` makes `sudo` neither use nor refresh its cached credential, so an approved call leaves nothing behind that a later `sudo` reached another way, such as `cmd=sudo; $cmd rm`, could use without a password. `SUDO_ASKPASS` points at a small script in the Run's folder that prints that variable; the script holds no secret.

`sudo -A` leaves the command's standard input alone, so `echo line | sudo tee file` still works, which `sudo -S` would break. `sudo` resets the environment by default, so the command itself doesn't see the password, and the script's other commands never get it in their environment.

## Tests

The Sender's keyring in the tests is GNOME Keyring on its own session bus in a container, whose socket is shared with the test through a mounted folder. The bus checks that a client's claimed user ID matches the one the kernel reports, and under rootless Docker the test's user appears as root inside the container. `internal/harness` therefore puts a small relay in front of the socket that rewrites the client's `AUTH EXTERNAL` line to the user ID the container sees, which it learns by having the container read the owner of a file the test made. The bus also drops a client whose user ID has no entry in the container's `/etc/passwd`, because it looks up the user's groups to apply its policy. Under rootful Docker, as on GitHub's runners, the test's user keeps its own ID (1001 there), which Alpine doesn't know, so the harness adds a user with that ID to the keyring container before the relay starts. The relay lives in the test harness, so ibx itself links no such code.

## Considered options

- **`sudo -S` with the password piped in.** Rejected because it takes over the command's standard input and, when no password is needed, the password becomes the command's input.
- **Unlocking `sudo` once with `sudo -S -v` and relying on its cached credential.** Rejected because without a terminal `sudo` keys the cache to the parent process, so the script's own calls wouldn't share it.
- **The password in the script's environment.** Rejected because every program the script starts would inherit it.
- **Keeping the waiting list per Checkout.** Rejected because one approval can cover every Machine and every Project, so the list would show the same command several times.
