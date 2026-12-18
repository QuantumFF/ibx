# ibx connects to other computers only through the ssh it starts

ibx sends no usage data and makes no network connection of its own. It reaches Machines by starting `ssh`, and `rsync` over `ssh`, so the person's SSH settings decide every connection.

`cmd/ibx/network_test.go` holds ibx to that. It lists every package linked into ibx and fails when one imports `net`, `net/...` or `crypto/tls`. Without those packages, Go code has no ordinary way to open a socket.

## Considered options

- **Run ibx in a container with no network and check that a Run still works.** Rejected because the container Machines in the tests are reached over the network, so the test would need a second path for SSH, and it would only cover the commands the test happens to run.
- **Trace `connect` calls with `strace` during a Run.** Rejected because CI runners don't always have `strace`, and like the container it only covers the paths a test runs.

## Consequences

- A package that needs a local socket, such as a D-Bus client for the keyring ([ADR 0006](0006-sudo-passwords-in-the-keyring.md)), must be added to `mayUseSockets` in the test, so a reviewer sees that change.
- The test checks imports, not system calls. Code that calls `syscall.Socket` directly would pass it, so a review must catch that.
