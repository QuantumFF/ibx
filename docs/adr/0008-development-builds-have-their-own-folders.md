# Development builds have their own folders

The Bash version uses the same command name and the same `~/.config/ibx` and `~/.local/state/ibx` folders, and agents on the maintainer's computer depend on it. A build of this ibx must not change its files.

A build that wasn't given a version with `-X main.version` is a development build. It uses `ibx-dev` instead of `ibx` in every folder name: `~/.config/ibx-dev` for settings, `~/.local/state/ibx-dev` for state, and, under the home folder of each Machine, `.local/state/ibx-dev/mirrors` for Mirrors and `.local/state/ibx-dev/helpers` for the helper. A release build uses `ibx`. `XDG_CONFIG_HOME` and `XDG_STATE_HOME` move the first two, as they do for the Bash version. `IBX_CONFIG_DIR`, `IBX_STATE_DIR` and `IBX_MIRROR_DIR` set each one directly, so a developer can run a build against any folder. `ibx dirs` prints the folders that a build uses.

Builds go to `bin/` in the repository, never to `~/.local/bin`. Tests give each Sender a temporary home folder ([ADR 0007](0007-test-machines-are-containers.md)), so the folders of every build they start are in that home.

## Considered options

- **Only the environment variables.** Rejected because a developer who forgets them would write into the Bash version's folders.
- **Every build uses `ibx-dev` until ibx replaces the Bash version.** Rejected because tests of a release build could not then show the folders it will use.

## Consequences

- A release build uses the Bash version's folders. The first release replaces the Bash version, so the two aren't meant to run side by side. The Bash version's files there (`host`, `log`, `cm/`, and a `.lock` and `.tree` file for each Checkout) have names that a release build never uses, so it leaves them alone and they can be deleted by hand.
