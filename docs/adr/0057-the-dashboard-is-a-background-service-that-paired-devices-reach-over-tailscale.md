# The dashboard is a background service that Paired Devices reach over Tailscale

Not built yet; until it is, ADR 0046 describes the code.

The person wants to approve a waiting `sudo` command from their phone when they're away from the desk, and a later CLIProxyAPI usage section ([ADR 0058](0058-the-dashboard-is-a-react-app-on-ui-sdk-with-shadcns-look-built-with-bun.md)) will need to record all day, whether or not a page is open. A dashboard that starts on demand and stops when its page closes ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)) can do neither, so the dashboard becomes a service that is always running, modelled on how T3 Code runs its own server. This replaces ADR 0046's listening, secret and stopping rules, and story 109's "nothing runs in the background".

## The service

`ibx service install` writes a systemd user unit that restarts the server whenever it stops, enables it and starts it. The server keeps running with no page open. On Linux a user service stops at logout unless lingering is on, so the command checks `loginctl` and says how to turn it on. ibx doesn't update itself as T3 Code does: the AUR package ([ADR 0022](0022-the-aur-package-is-made-from-a-release.md)) leaves updates to pacman, and a second updater would fight it.

## Reaching it

The server listens on `127.0.0.1` on a fixed port, so a bookmark keeps working. It isn't the Bash version's `7429`, which that version's socket unit holds. When turned on, ibx runs `tailscale serve` on an HTTPS port of its own, so devices on the person's tailnet reach it with a real certificate. T3 Code already holds port 443 on the same tailnet name. There is no LAN mode: one would send `sudo` passwords and Project Secrets over Wi-Fi without encryption.

## Paired Devices

A browser gets in by pairing. `ibx pair` shows a QR code and a link carrying a one-use code that lasts 5 minutes, in the address's fragment, so it never reaches a log or a proxy. The browser trades the code for an `HttpOnly`, `SameSite=Strict` cookie. The cookie is renewed while the device is in use, and a device left idle for 30 days has to pair again. A page in the dashboard lists every Paired Device, with a button that removes it and closes its open streams. `ibx dashboard` on the computer itself pairs that computer's browser the same way when standard input is a terminal. Without one, as from the launcher entry of [ADR 0056](0056-a-launcher-opens-the-dashboard-through-a-flag-and-an-entry-ibx-writes.md), it only opens the dashboard's address: a browser already paired gets in, and one that isn't is told to run `ibx pair` in a terminal. Otherwise an agent with a display could pair a browser by running `ibx dashboard --open`.

`ibx pair` runs only with standard input on a terminal, the test `ibx approve` makes ([ADR 0024](0024-a-person-approves-project-settings-in-a-terminal.md)). Only a person can pair, so a Paired Device may do everything the dashboard offers, including approving `sudo` with its password and saving Project Secrets. This replaces [ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md)'s rule that only a dashboard started in a terminal approves.

ADR 0046's other checks stay in `dashboard.Access.Guard`: the `Host` must be the loopback address or the tailnet name, which stops DNS rebinding against a server that is always up, and requests that change something must come from the dashboard's own origin.

## Several Senders

Approvals and the Run log live on each Sender. The Sender whose dashboard is open asks the other Senders over SSH for theirs, as it already asks every Machine for its report, so one Paired Device sees everything that waits in the Pool. A Sender that doesn't answer is shown as unreachable.

## Considered options

- **An optional service, with the on-demand dashboard kept as the default.** Rejected because it means two lifecycles to test, and the person wants the dashboard always available.
- **A LAN mode over plain HTTP, as T3 Code has.** Rejected because of the passwords and secrets it would carry.
- **A password, or trusting anything on the tailnet.** A password is one more secret that an agent reading the config could learn. Trusting the tailnet would let any device or service on it approve `sudo`.
- **The page connects to each Sender directly, as T3 Code's clients connect to each environment.** Rejected because it needs tokens kept in the browser and CORS for every Sender, where ibx already has SSH to each of them.
- **One Sender as a hub that the others report to.** Rejected because it is the central server [ADR 0001](0001-general-tool-for-one-persons-machines.md) rules out.
