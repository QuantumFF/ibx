# Releases are static files on GitHub

Pushing a tag such as `v0.1.0` runs `.github/workflows/release.yml`. It runs `scripts/check`, then `scripts/build-release`, which builds `ibx-linux-amd64` and `ibx-linux-arm64` with `CGO_ENABLED=0` and the version from the tag without its `v`, and writes their SHA-256 sums to `SHA256SUMS`. A second job attaches the three files to a GitHub release. Only that job may write to the repository.

The files are static, so they run on any Linux of either processor with no runtime or library to install. Their names carry no version, so `releases/latest/download/ibx-linux-amd64` always gives the newest one and the README needs no change for each release.

A dry run builds the same files without publishing them. Starting the workflow by hand with a version runs only the build job, which keeps the files as a workflow artifact. `scripts/build-release 0.1.0 bin/release` does the same on a developer's computer. `actionlint` in `scripts/check` checks the workflow.

`scripts/build-release` refuses the version `dev`, because a build with that version is a development build ([ADR 0008](0008-development-builds-have-their-own-folders.md)).

Every merge to `main` also publishes an Edge Build of the same files ([ADR 0060](0060-ibx-updates-itself-from-the-edge-build-on-a-timer.md)).

## Considered options

- **GoReleaser.** Rejected because two `go build` lines and `sha256sum` do the job, and another tool would need its own version pin and config.
- **A version in each file name.** Rejected because the "latest" download link would then change with every release.

## Consequences

- A release build uses the Bash version's folders ([ADR 0008](0008-development-builds-have-their-own-folders.md)), so the README tells people to remove the Bash version and its hook before installing a release.
- Supporting another system, such as macOS, means another line in `scripts/build-release` and another name in its test and the README.
