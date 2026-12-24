# ibx connects to other computers only through the ssh it starts

ibx sends no usage data and makes no network connection of its own. `ibx update` is the one command that reaches a computer outside the Pool, by starting `curl` and `gh` ([ADR 0060](0060-ibx-updates-itself-from-the-edge-build-on-a-timer.md)). It reaches Machines by starting `ssh`, and `rsync` over `ssh`, so the person's SSH settings decide every connection.

`cmd/ibx/network_test.go` holds ibx to that. It lists every package linked into ibx and fails when a package outside Go's standard library imports `net`, `net/...`, `crypto/tls` or a standard package that imports one of them, such as `log/syslog`. Without those packages, Go code has no ordinary way to open a socket. Standard packages import each other freely; what the test watches is which of ibx's own and third-party packages reach them.

## Considered options

- **Run ibx in a container with no network and check that a Run still works.** Rejected because the container Machines in the tests are reached over the network, so the test would need a second path for SSH, and it would only cover the commands the test happens to run.
- **Trace `connect` calls with `strace` during a Run.** Rejected because CI runners don't always have `strace`, and like the container it only covers the paths a test runs.

## Consequences

- A package that needs a local socket must be added to `mayUseSockets` in the test, so a reviewer sees that change. The D-Bus client for the keyring ([ADR 0041](0041-sudo-commands-wait-for-approval-and-the-password-reaches-sudo-through-askpass.md)) is the first: `godbus/dbus` reaches the session bus through a Unix socket on the same computer, so it opens no network connection. A package of ibx's own that imports `net` still fails the test.
- The dashboard, `internal/dashboard`, is the second ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)). It listens with `net/http` on `127.0.0.1` only and never dials out. Other computers reach it only when the person has ibx start `tailscale serve`, which forwards to that address ([ADR 0057](0057-the-dashboard-is-a-background-service-that-paired-devices-reach-over-tailscale.md)).
- The test checks imports, not system calls. Code that calls `syscall.Socket` directly would pass it, so a review must catch that.
