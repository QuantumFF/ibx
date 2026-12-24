# ibx updates itself from the Edge Build, on a timer

The person wants each change on their own computer soon after it merges. Tagging a release and downloading it by hand ([ADR 0013](0013-releases-are-static-files-on-github.md)) took days, and there is no AUR package to leave the work to. This replaces the rule in [ADR 0057](0057-the-dashboard-is-a-background-service-that-paired-devices-reach-over-tailscale.md) that ibx doesn't update itself.

## The Edge Build

After `scripts/check` and the AUR check pass on `main`, CI builds the release files and replaces the ones on a GitHub prerelease named `edge`. A prerelease leaves the `releases/latest` links on the last tagged release. The version comes from `git describe`, such as `0.1.0-7-g849af54`, so it isn't `dev` and the build uses the release folders ([ADR 0008](0008-development-builds-have-their-own-folders.md)).

Only the publishing job may write to the repository. The job that builds runs npm packages' code, so it can only read.

`scripts/publish-edge` compares the commit in the prerelease's notes with its own and publishes nothing when its own is older, so running an old CI run again can't take every computer back. It reads the notes because the `edge` tag never moves: GitHub may refuse a workflow's token that points a tag at a commit with different workflow files. `SHA256SUMS` goes up last. A computer that checks during an upload finds a file that doesn't match, changes nothing and tries again later.

## Installing it

`ibx update` compares the program's SHA-256 with `SHA256SUMS`. When they differ, it downloads the new build into a folder beside the program, checks it, runs its `ibx version`, copies the current program to `ibx.previous` and renames the new one into place. There is no moment without an `ibx`, which matters because every agent's hook runs it. If `ibx-linux-<arch>` for another processor sits beside the program, it changes too, because a Sender must send a helper of its own build ([ADR 0009](0009-the-sender-talks-to-the-helper-in-frames.md)).

The current program is copied, not renamed. A running ibx finds its own path through the kernel, which follows a rename, so a dashboard open during the update would call itself `ibx.previous`.

`ibx update rollback` puts `ibx.previous` back and records the SHA-256 of the build it left. Automatic updates skip that build, or the timer would install it again within 10 minutes. `ibx update` by hand installs it anyway.

ibx refuses when it is a development build, and when it can't write to the program's folder, as with a package in `/usr/bin`.

## Who built it

The checksum comes from the same place as the build, so it shows a damaged download and nothing more. CI also signs each Edge Build with a GitHub attestation and uploads the signature. When `gh` is installed, ibx has it check that this repository's `ci.yml` built the file from `main`, and refuses the build otherwise. `gh` needs no login for this, since the signature is downloaded with the build. Without `gh`, ibx relies on HTTPS and the checksum, and `ibx update status` and the dashboard say that nothing checked who built the update. Requiring `gh` would leave a computer without it on an old build. The timer finds `gh` on systemd's `PATH`, which can lack folders that the shell's has. Neither helps against someone who can merge to `main`.

## Downloading with curl

ibx starts `curl`, as it starts `ssh` for Machines, and `gh` may fetch Sigstore's public keys, so ibx itself still contains no code that opens a network connection and the test of [ADR 0014](0014-ibx-connects-only-through-ssh.md) stays as it is.

## The timer

`ibx update auto on` writes a systemd user service and a timer that runs it every 10 minutes, and `ibx update auto off` deletes them. They are off until the person turns them on. A development build can't change them or show them as its own ([ADR 0008](0008-development-builds-have-their-own-folders.md)). A scheduled update that fails exits with 0 and records the reason for `ibx update status` and the dashboard, because a laptop without a network would otherwise show a failed unit all day.

The unit holds the program's absolute path and state folder, because a systemd user service doesn't get the shell's `PATH` or `IBX_STATE_DIR`.

## On the dashboard

The Updates page does what the commands do, through `dashboard.Operations`. It needs no terminal ([ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md)), because the commands don't either. A dashboard that is open during an update keeps running the old build and says so. Once the dashboard is a service (ADR 0057), an update has to restart it.

## Considered options

- **A nightly release.** Rejected because a change would wait up to a day, and a bad one would still arrive.
- **Checking for an update in `ibx run`.** Rejected because it would slow down agents' commands and never run on an idle computer.
- **Building from source on the person's computer.** Rejected because it needs Go and Bun there and skips CI.
- **Go's HTTP client and a Sigstore library.** Rejected because they would put network code into ibx, which ADR 0014 rules out.
- **A choice between the Edge Build and tagged releases.** Left out until someone asks for it.

## Consequences

- A bad merge reaches the person's agents within minutes. CI, the start check and `ibx update rollback` are the protection.
- ibx 0.1.0 has no `ibx update`, so the first Edge Build is installed by hand.
