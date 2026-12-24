# ibx

Runs heavy commands from coding agents on a pool of your own machines, at home or in the cloud, and picks the machine for each command by load.

ibx is still being designed.

## Try it

Each [release](https://github.com/QuantumFF/ibx/releases) has one file for each processor, `ibx-linux-amd64` and `ibx-linux-arm64`, and a `SHA256SUMS` file to check them. A file is the whole program, so it needs no package manager or runtime. These commands download the file for this computer, check it, and run it:

```sh
arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
curl -fLO "https://github.com/QuantumFF/ibx/releases/latest/download/ibx-linux-$arch"
curl -fLO https://github.com/QuantumFF/ibx/releases/latest/download/SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS
chmod +x "ibx-linux-$arch"
"./ibx-linux-$arch" version
```

Don't install it over an existing `ibx`. A release uses the same folders as the earlier Bash version of ibx, so the two would change each other's files. [ADR 0008](docs/adr/0008-development-builds-have-their-own-folders.md) explains the folders.

ibx runs on Linux. Inside WSL it works, but support is experimental, and ibx says so the first time it runs there.

## Stay up to date

Every change that passes its checks on `main` is published as the [Edge Build](https://github.com/QuantumFF/ibx/releases/tag/edge). These commands need a build newer than 0.1.0. To get one, use the commands above with `releases/download/edge` in place of `releases/latest/download`, and put the file where you want to keep it, such as `~/.local/bin/ibx`.

```sh
ibx update             # install the newest build now
ibx update auto on     # look for one every 10 minutes and install it, with a systemd user timer
ibx update rollback    # go back to the build before
ibx update status
```

The Updates page of `ibx dashboard` does the same. Update only the computers you start Runs from: ibx copies its own build to the other Machines. When ibx finds `gh`, it also has it check that GitHub built the download from this repository's `main` branch.

## The dashboard

The dashboard shows every Machine and Run, and lets you approve commands that wait. It runs all the time as a systemd user service:

```sh
ibx service install    # start it now and whenever you log in
ibx dashboard          # open it on this computer
```

To open it from your phone or another computer, connect both to your [Tailscale](https://tailscale.com) network and run these on the computer that runs the dashboard:

```sh
ibx service tailscale on    # serve it to your tailnet over HTTPS
ibx pair                    # show a QR code and a link that let one browser in
```

A link works once, within 5 minutes. The Devices page lists the browsers you let in and removes them.

## Privacy

ibx sends no usage data. It connects to your machines only through the `ssh` command it starts. `ibx update` starts `curl` to download from GitHub, and `gh` to check the signature. `ibx service tailscale on` has Tailscale serve the dashboard to your own tailnet, and to nobody else.

## Licence

[Apache 2.0](LICENSE)
