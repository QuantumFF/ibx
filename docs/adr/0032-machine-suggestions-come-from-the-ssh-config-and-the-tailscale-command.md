# Machine suggestions come from the SSH config and the tailscale command

`ibx machine suggest`, and `ibx machine add` without a name, list names the person could add. `machine.Suggest` builds the list, so the dashboard shows the same one.

## Where the names come from

- **The SSH config.** Every name on a `Host` line of `~/.ssh/config` and the files its `Include` lines name. Patterns (`*`, `?`, `!`) are left out, since ssh can't connect to them. `Match` blocks and `/etc/ssh/ssh_config` are skipped: a `Match` names no host, and the system file rarely does.
- **Tailscale.** ibx runs `tailscale status --json` and reads its peers, because [ADR 0014](0014-ibx-connects-only-through-ssh.md) keeps ibx from talking to `tailscaled`'s socket itself. A peer's name is the first label of its MagicDNS name, the name `ssh` resolves on a tailnet; the `HostName` field is the computer's own name and may differ. Only Linux and Windows peers are listed: Machines run Linux, and Windows can through WSL ([ADR 0015](0015-wsl-says-it-is-experimental-once.md)). Offline peers stay in the list, marked offline. The command gets five seconds.

Names already in the Pool, and names `pool.CheckName` rejects, are left out. A name from both sources is listed once with both.

## When a source is missing

No SSH config or no `tailscale` on `PATH` gives no names from it and no message. A `tailscale` that fails, such as when `tailscaled` isn't running, adds a note with its error. Neither stops the person from adding a Machine by name.

## Considered options

- **Reading the SSH config with `ssh -G`.** Rejected because `ssh -G` resolves one host the person already named; it can't list the hosts.
- **Tailscale's local API over its socket.** Rejected by ADR 0014.
