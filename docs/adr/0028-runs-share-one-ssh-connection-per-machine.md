# Runs share one SSH connection to each Machine

Every `ssh` that ibx starts, including the ones `rsync` starts, carries `ControlMaster=auto`, `ControlPath=<socket folder>/%C` and `ControlPersist=10m`. The first connection to a Machine stays open in the background for 10 minutes after its last use, and every later session, copy and Run to that Machine goes through it. A Run makes five or six sessions, and without sharing each one paid for a full SSH handshake. [`docs/sync-speed.md`](../sync-speed.md) has the numbers.

## The socket folder

A Unix socket path can't be longer than about 104 bytes, and `%C` alone takes 40. Test Senders keep their state in long temporary folders, and a person's home folder may be deep too, so the sockets don't live in the state folder. They go in `ibx` under `$XDG_RUNTIME_DIR`, or in `ibx-<uid>` under the system's temporary folder when that variable is unset. A development build uses `ibx-dev` and `ibx-dev-<uid>`, as [ADR 0008](0008-development-builds-have-their-own-folders.md) asks. `internal/dirs` names the folder.

ibx shares connections only when that folder is a real folder owned by the person with no access for anyone else, and when its path fits the limit and has no characters that `ssh` or `rsync` would read specially. Otherwise it connects without sharing, as before; a Run is slower but works.

The options on ibx's command line come before the person's `~/.ssh/config`, so ibx shares its connections even when that file turns sharing off for the host.

## A connection that went quiet

When the network is cut, the shared connection hangs, and a new session through it would hang as well instead of timing out. So when a Run's session hears nothing for 20 seconds, the limit in [ADR 0018](0018-runs-outlive-the-ssh-session.md), ibx also closes the shared connection with `ssh -O exit`, and the next attempt to attach opens a new one with the usual connection timeout. Other sessions that shared the closed connection were hanging on the same network and attach again the same way.

## Considered options

- **A socket in the state folder, as the Bash version did.** Rejected because test state folders are too long for a socket path.
- **An SSH library inside ibx that keeps one connection.** Rejected by [ADR 0014](0014-ibx-connects-only-through-ssh.md): ibx connects only through the person's `ssh`.
- **No sharing.** Rejected because handshakes were the largest part of a Run's overhead.

## Consequences

- A background `ssh` stays for 10 minutes after the last Run to each Machine.
- A port forward to a Machine opens its own connection with `ControlMaster=no` and `ControlPath=none`, as [ADR 0026](0026-a-servers-port-comes-through-its-own-ssh.md) records, so that ending the forward doesn't end the shared connection.
- Inside an agent's sandbox `ssh` can't create the socket, as [`docs/agent-hooks.md`](../agent-hooks.md) records. That is one more reason ibx runs outside the sandbox.
