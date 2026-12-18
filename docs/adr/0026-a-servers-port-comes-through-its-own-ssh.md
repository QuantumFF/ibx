# A server's port comes through its own ssh

`ibx serve PORT COMMAND` starts COMMAND as a Run and, for as long as the Run lasts, forwards PORT on the Sender to the same port on the Machine. The forward is a second `ssh` with `-L`, so ibx still opens no socket of its own ([ADR 0014](0014-ibx-connects-only-through-ssh.md)). When the Run ends, by itself, with `ibx stop` or with Ctrl-C, ibx ends the forward too.

## How the forward behaves

- It listens on `127.0.0.1` only. Binding `localhost` would listen on both `127.0.0.1` and `::1`, and `ssh` counts a forward as open when either succeeds, so a port that another program already holds on `127.0.0.1` would pass unnoticed.
- It connects to `localhost` on the Machine, because dev servers listen there by default, some on `::1` alone.
- `ExitOnForwardFailure=yes` and a line the remote end prints once the forward is up let ibx fail with exit code 125 before the Run starts when the port can't be opened.
- `ControlMaster=no` and `ControlPath=none` keep it off a shared connection, so ending this `ssh` ends the forward. A forward added through a shared connection belongs to the master and outlives the client that asked for it.
- The remote end reads its input until it closes, and ibx holds that input. If ibx is killed, the input closes and the forward ends with it.
- The `ssh` runs in its own session, so Ctrl-C in the terminal reaches ibx alone, as for the Run's own `ssh` ([ADR 0018](0018-runs-outlive-the-ssh-session.md)).
- A Run outlives a dropped connection, so the forward does too: when its `ssh` ends while the Run goes on, ibx says so once and opens it again every second.

## Considered options

- **A flag on `ibx run`.** Rejected because `ibx run` joins all its arguments into the command, so a flag would change the meaning of commands that start with one.
- **Forwarding through the Run's own `ssh`.** Rejected because the helper's session reconnects on its own schedule, and a forward tied to it would come and go with every attach.
