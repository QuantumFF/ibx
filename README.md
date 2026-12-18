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

ibx sends no usage data. It connects to your machines only through the `ssh` command it starts.

## Licence

[Apache 2.0](LICENSE)
