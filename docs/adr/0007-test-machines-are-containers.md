# Test Machines are Docker containers with a real SSH server

End-to-end tests build `ibx` and drive it against Machines that are Docker containers running `sshd`, as the spec's Testing Decisions ask. `internal/harness` owns this. Each container gets a random `ibx-test-…` name, so test runs in parallel worktrees don't collide, and it reaches the Sender on a port that Docker publishes on `127.0.0.1` only. A test gets the Machine's name, port and key, can cut or restore its network and pause or resume it, and can read its disk.

Tests fail rather than skip when Docker is missing or not running. A skipped test passes without notice in `scripts/check`, and CI would then run less than a person thinks it does.

## Starting a container again when its port is taken

Docker picks the published port itself, counting up through the kernel's range for outgoing connections. It can't see the ports that other programs on the host hold. `ssh`, `rsync` and test servers take outgoing ports from that same range, and a closed connection holds its port for another minute. When Docker picks one of those ports, `docker run` fails with `address already in use`, which rootless Docker reports from RootlessKit. Many tests in parallel worktrees open many connections, so this happens often enough to fail a run. The harness runs the container again, up to 20 times, only on that error. Each new attempt gets the next port, because `--rm` has already removed the failed container. Any other error fails the test at once.

## Cutting the network

Cutting adds `iptables` rules inside the container that drop every packet on `eth0`, so the container needs `NET_ADMIN`. The address and the published port stay the same, so restoring removes the rules and nothing else changes. Connections that were open hang as they do on a real network drop, and new ones time out instead of being refused.

A cut alone rarely ends a connection, because TCP resends what was lost once the network is back. To end one, as a restarted router or a changed address does, a test also drops the Machine's connections, which kills each `sshd-session` process there. While the network is cut, the Sender learns of it only when its next packet after restoring meets a reset.

Pausing uses `docker pause`, which freezes every process of the Machine, like a computer that has hung or gone to sleep.

## The Sender's SSH settings

`ssh` reads `~/.ssh/config` from the home folder in the system's user database, not from `$HOME`. To keep the developer's own SSH settings out of tests, the harness puts a wrapper named `ssh` first on the Sender's `PATH`, and the wrapper passes its own config file with `-F`. `rsync` and anything else that runs `ssh` through `PATH` gets the same settings. The Sender also gets a temporary `HOME` and XDG folders, and loses every `IBX_` variable and the SSH agent, so a test sees neither the developer's settings nor theirs.

## Noticing a cut quickly

ibx's SSH keepalive gives up on a silent connection after about 2 minutes, so a shared connection ([ADR 0028](0028-runs-share-one-ssh-connection-per-machine.md)) opened before a cut hangs that long, and a command such as `ibx machine pause` waits with it. A test that only needs a Machine to be unreachable calls `NoticeCutsWithin` on its Sender before adding the Machine. The wrapper then passes a shorter `ConnectTimeout` and keepalive ahead of ibx's options, and ssh takes the first value it gets for each option. ibx goes down the same path as with its own settings, only sooner. A test about surviving a brief cut keeps ibx's settings.

## Running tests in parallel

The container tests in `cmd/ibx` and `internal/harness` call `t.Parallel()`, and the `paralleltest` linter fails `scripts/check` on a test there that doesn't. They spend most of their time waiting on SSH and containers, so one after another they took over 7 minutes, near CI's 15-minute limit. Tests can share a process because each Sender has its own `HOME`, each container its own name and port, and no test changes the environment of the test process. Steps inside one test that build on each other stay sequential subtests.

`harness.Main`, which the package's `TestMain` calls, makes one folder for the test binary and deletes it at the end. Each `ibx` build variant is built into it once and shared, since no test writes to the binary or its folder.

A test that writes a program and then starts it can fail with `text file busy`. Linux refuses to start a file that any process has open for writing, and a process that another test forks at that moment holds a copy of the open file until it starts its own program. `harness.WriteProgram` holds Go's `syscall.ForkLock` while it writes, so no process is forked in between. Parallel tests write every program they start through it.

## Containers that outlive a test

Each test removes its containers when it ends. A test process that is killed can't, so containers also start with `--rm` and stop `sshd` after 30 minutes, which removes them.

## Considered options

- **`docker network disconnect` to cut the network.** Rejected because the container loses its published port, and reconnecting it gives a different port, so the Machine's SSH settings would change under the test.
- **Connecting to the container's own address.** Rejected because it works only with Docker's bridge network on a Linux host, not with rootless Docker or Docker Desktop.
- **A pretend SSH server in Go.** Rejected because tests would not show how the real `ssh`, `sshd` and `rsync` behave when a connection drops.
- **An image from a registry.** Rejected because the harness builds a small Alpine image from its own Dockerfile, tagged by its hash, and Docker caches it. Changing the packages is a one-line change and needs no registry.
- **Picking a free port in the harness and passing it to `--publish`.** Rejected because the port can still be taken between the harness closing its check and Docker binding it, so the harness would need the same retry anyway.
