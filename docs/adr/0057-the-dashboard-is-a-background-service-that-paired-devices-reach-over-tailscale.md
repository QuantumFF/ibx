# The dashboard is a background service that Paired Devices reach over Tailscale

Everything here is built except [Several Senders](#several-senders).

The person wants to approve a waiting `sudo` command from their phone when they're away from the desk, and to open the dashboard of one computer from another. A later CLIProxyAPI usage section ([ADR 0058](0058-the-dashboard-is-a-react-app-on-ui-sdk-with-shadcns-look-built-with-bun.md)) will need to record all day, whether or not a page is open. A dashboard that starts on demand and stops when its page closes ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)) can do none of these, so the dashboard is a service that is always running, modelled on how T3 Code runs its own server. This replaces ADR 0046's listening, secret and stopping rules, and story 109's "nothing runs in the background".

## The service

`ibx service install` writes a systemd user unit that restarts the server whenever it stops, enables it and starts it. The server keeps running with no page open, and asks the Machines for nothing until a page does. On Linux a user service stops at logout unless lingering is on, so the command checks `loginctl` and says how to turn it on.

The unit holds the shell's `PATH` from when the person installed it, because the dashboard starts `ssh`, `rsync`, `curl` and `gh`, and systemd's own `PATH` can lack their folders. It doesn't hold `SSH_AUTH_SOCK`: a shell opened over SSH may have a forwarded agent that is gone an hour later. A person whose keys live only in an agent sets it in systemd's user environment.

`KillMode=process` stops only the server. Its `ssh` starts the shared connection that Runs also use, and systemd would otherwise end that connection, and the Runs on it, at each restart.

The running server holds a lock in the state folder. `ibx pair`, `ibx dashboard` and `ibx service status` test that lock, so they need no network code and no systemd to know whether it runs.

## Running the new build after an update

The server looks every 2 seconds whether its program is still the file it started from. When it isn't, the server finishes the requests under way, for up to a minute, and exits, and systemd starts the new build. So every way of replacing the program works, `ibx update`, `ibx update rollback` and a package manager included, and an update started from the page still gets its answer. A `sudo` password the page was asking for is forgotten, and `ibx sudo password` saves it instead.

A page that was open connects again by itself. When the build changed, an alert offers to reload the page, rather than reloading it, because the person may be typing in a form.

## Reaching it

The server listens on `127.0.0.1` on port 7430, and a development build on 7431, so a bookmark keeps working. Its address is `http://ibx.localhost:7430`, or `ibx-dev.localhost` for a development build, which browsers resolve to the computer itself. The Bash version's socket unit held `7429`. `ibx service install --port` chooses another.

`ibx service tailscale on` runs `tailscale serve` with HTTPS on the same port number, so devices on the person's tailnet reach the dashboard with a real certificate. It refuses when Tailscale already serves something else on that port, and `ibx service tailscale off` removes only ibx's own entry. T3 Code holds ports 443 and 8443 on the same tailnet name. There is no LAN mode: one would send `sudo` passwords and Project Secrets over Wi-Fi without encryption.

## Paired Devices

A browser gets in by pairing. `ibx pair` prints a link carrying a one-use code that lasts 5 minutes, in the address's fragment, so it never reaches a log or a proxy. With Tailscale on, the link has the tailnet name and a QR code comes with it. The browser trades the code for an `HttpOnly`, `SameSite=Strict` cookie. A browser that is already paired and opens a new link stays one Paired Device.

`internal/pairing` keeps the devices in the state folder. It stores only the SHA-256 of each code and cookie, so reading the file lets nobody in. A device left idle for 30 days has to pair again. The server decides that from when it last saw the device, and the cookie itself lasts longer, because an open page can stay on one stream for weeks without a response that could renew a cookie.

The Devices page lists every Paired Device, with a button that removes it. Each open stream checks its device every 2 seconds, even while it waits for a Machine, so a removed one loses its streams within that time.

`ibx dashboard` on the computer itself pairs that computer's browser the same way when standard input is a terminal. Without one, as from the launcher entry of [ADR 0056](0056-a-launcher-opens-the-dashboard-through-a-flag-and-an-entry-ibx-writes.md), it only opens the dashboard's address, or shows a desktop notification when the service isn't running: a browser already paired gets in, and one that isn't is told to run `ibx dashboard` in a terminal. Otherwise an agent with a display could pair a browser by running `ibx dashboard --open`.

A browser pairs with one address, because `ibx.localhost` and the tailnet name don't share cookies. So the page for an unpaired browser names the command that pairs the address it was opened at: `ibx dashboard` on `ibx.localhost`, and `ibx pair` on the tailnet name. With Tailscale on, `ibx pair` links to the tailnet name, and a person who followed it from `ibx.localhost` would find the launcher's page still unpaired.

`ibx pair` runs only with standard input on a terminal, the test `ibx approve` makes ([ADR 0024](0024-a-person-approves-project-settings-in-a-terminal.md)). Only a person can pair, so a Paired Device may do everything the dashboard offers, including approving `sudo` with its password and saving Project Secrets. This replaces [ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md)'s rule that only a dashboard started in a terminal approves.

## What an unpaired browser gets

`dashboard.Access.Guard` decides every request. The `Host` must be `ibx.localhost` or the tailnet name, which stops DNS rebinding against a server that is always up. The app's own files then go to anyone who can reach the server, because the browser needs them to read the code from the fragment, and they hold nothing about the Pool. They also answer when another site links to them, or a pairing link opened from a terminal inside a web page, such as T3 Code's, would be refused. Everything else needs the dashboard's own origin, as in ADR 0046, and a Paired Device, unknown paths included.

Cookies don't separate ports, so a dashboard at `127.0.0.1` would hand its cookie to every development server the person opens there, and an agent may have written that server. ADR 0046 accepted this for the minutes its dashboard was open, but this cookie lasts for weeks and approves `sudo`. The dashboard therefore has a host name of its own on this computer and refuses `127.0.0.1` as a `Host`. This stops servers that receive the cookie by accident. A hostile one could still send the browser to its own port on `ibx.localhost`, and as in [ADR 0024](0024-a-person-approves-project-settings-in-a-terminal.md), ibx protects against mistakes there, not against an agent that sets out to attack. On the tailnet the name belongs to the computer, so every server that `tailscale serve` puts there, such as T3 Code's, still receives the cookie. ibx accepts that, because only the person chooses what is served there. Those servers' pages can't use the cookie, because the guard refuses their origin.

## Several Senders

Not built yet: the dashboard shows the approvals and the Run log of the Sender it runs on.

Approvals and the Run log live on each Sender. The Sender whose dashboard is open will ask the other Senders over SSH for theirs, as it already asks every Machine for its report, so one Paired Device sees everything that waits in the Pool. A Sender that doesn't answer will be shown as unreachable.

## Considered options

- **An optional service, with the on-demand dashboard kept as the default.** Rejected because it means two lifecycles to test, and the person wants the dashboard always available.
- **A LAN mode over plain HTTP, as T3 Code has.** Rejected because of the passwords and secrets it would carry.
- **A password, or trusting anything on the tailnet.** A password is one more secret that an agent reading the config could learn. Trusting the tailnet would let any device or service on it approve `sudo`.
- **The page connects to each Sender directly, as T3 Code's clients connect to each environment.** Rejected because it needs tokens kept in the browser and CORS for every Sender, where ibx already has SSH to each of them.
- **One Sender as a hub that the others report to.** Rejected because it is the central server [ADR 0001](0001-general-tool-for-one-persons-machines.md) rules out.
- **`ibx update` restarts the service with `systemctl`.** Rejected because an update from the page would stop the server that has to answer it, and a package manager wouldn't restart anything.
