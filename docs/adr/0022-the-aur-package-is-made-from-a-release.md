# The AUR package is made from a release

The AUR package `ibx-bin` installs the release file for the computer's processor ([ADR 0013](0013-releases-are-static-files-on-github.md)) as `/usr/bin/ibx`. The `-bin` ending is the AUR's name for a package that installs a built file rather than building from source.

The repository holds `packaging/aur/PKGBUILD.in`, a PKGBUILD with `@VERSION@`, `@SHA256_AMD64@` and `@SHA256_ARM64@` in place of the version and checksums. `scripts/aur-package VERSION SHA256SUMS OUTPUT_FOLDER` fills them from a release's `SHA256SUMS` and writes the PKGBUILD to publish. The repository never holds a PKGBUILD with a version or checksums, so it can't fall out of step with the releases, and none is needed before the first release exists. To publish, download `SHA256SUMS` from the release, run the script, add the `# Maintainer:` line and `.SRCINFO` (`makepkg --printsrcinfo`), and push to the AUR.

`scripts/check-aur VERSION RELEASE_FOLDER` builds the package from files that `scripts/build-release` made, with makepkg checking them against the checksums, runs `namcap` on the PKGBUILD and the package, and runs the packaged `ibx version`. The `aur` job in CI runs it in an `archlinux:base-devel` container, because makepkg and namcap exist only on Arch.

`check-aur` accepts these namcap warnings and fails on any other:

- **Missing Maintainer tag.** The tag names whoever publishes the package, so it's added when publishing.
- **No full RELRO and no PIE.** Release files are static Go programs built with `CGO_ENABLED=0` ([ADR 0013](0013-releases-are-static-files-on-github.md)). They load no shared libraries, which is what those protections guard.
- **`git`, `openssh` and `rsync` may not be needed.** namcap looks for linked libraries, but ibx starts these programs as commands ([ADR 0002](0002-ssh-and-rsync-with-a-helper.md)), so it can't see that ibx needs them.

## Considered options

- **A PKGBUILD with a version and checksums in the repository, updated for each release.** Rejected because before the first release its checksums would be made up, and after each release it would be wrong until someone updated it.
- **A package that builds ibx from source.** Rejected because it needs Go on the user's computer and would build a different file from the one the release checks.

## Consequences

- The package has no install message about the Bash version's folders. A release build shares them ([ADR 0008](0008-development-builds-have-their-own-folders.md)), but releases wait until the Bash version is gone, so no one who installs the package has both. `/usr/bin/ibx` and the Bash version's `~/.local/bin/ibx` are different files, so the package can't overwrite it.
- Another processor in `scripts/build-release` means another `source_` and `sha256sums_` line in the PKGBUILD and another file in `scripts/check-aur`.
