# A launcher opens the dashboard through a flag and an entry ibx writes

`ibx dashboard` started `xdg-open` only when standard input was a terminal ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)). An app launcher gives it no terminal, so nothing opened, and the link went to a standard output that nobody reads. The person worked around it with a script that read the link from that output and ran `xdg-open` on it.

## The flag

`ibx dashboard --open` starts `xdg-open` with the address whenever `DISPLAY` or `WAYLAND_DISPLAY` is set, with or without a terminal. Plain `ibx dashboard` keeps the rule of ADR 0046, so an agent or a test that runs it gets no browser window. An agent's session often has a display set, since the agent runs inside a desktop session, so a display alone can't be the signal.

`--open` never pairs a browser unless standard input is a terminal ([ADR 0057](0057-the-dashboard-is-a-background-service-that-paired-devices-reach-over-tailscale.md)), because an agent can run `ibx dashboard --open` too. A browser that isn't paired is told to run `ibx dashboard` in a terminal.

## The entry

`ibx dashboard --install-launcher` writes a Desktop Entry to `$XDG_DATA_HOME/applications`, or `~/.local/share/applications` when `XDG_DATA_HOME` is unset. Its `Exec` line is the absolute path of the running ibx followed by `dashboard --open`, and it sets `Terminal=false`. The command prints the paths it wrote. `--remove-launcher` deletes the same files, and does nothing when they are already gone.

The path comes from the running executable rather than a bare `ibx`. A launcher's `PATH` often leaves out `~/.local/bin`, and a bare name in a development build's entry would start the release. A moved executable leaves the entry pointing at the old path, and running `--install-launcher` again from the new place fixes it.

`Exec` follows the quoting rules of the Desktop Entry Specification. An argument that holds a reserved character goes in double quotes, with `"`, `` ` ``, `$` and `\` escaped inside them. Every `%` is doubled, and the line is then escaped as a string value. A path with a control character is refused, since a launcher can't be relied on to read one back.

A development build names its entry `ibx-dev-dashboard.desktop` and calls it "ibx dashboard (development build)". A release names it `ibx-dashboard.desktop` and calls it "ibx dashboard". This follows the folder names of [ADR 0008](0008-development-builds-have-their-own-folders.md), so a development build never overwrites a release's entry, and the launcher lists both with names that tell them apart. `internal/dirs` resolves the entry's path with the other folders.

The icon is an SVG embedded in ibx. `--install-launcher` writes it beside the entry, with the same name and `.svg` in place of `.desktop`, and `Icon` names it by absolute path, which the specification allows.

## Considered options

- **Start `xdg-open` whenever a display is set.** Rejected because an agent in a desktop session would open a browser window each time it ran `ibx dashboard`.
- **Guess that a launcher started ibx, from variables such as `XDG_ACTIVATION_TOKEN`.** Rejected because launchers set different variables or none, and an agent started from a launcher would inherit them.
- **An icon name in the icon theme, under `icons/hicolor`.** Rejected because some desktops show a new theme icon only after their icon cache is rebuilt. An absolute path shows at once, and keeps both files in one folder for `--remove-launcher`.
- **Quote every argument in `Exec`.** Rejected because quotes around `dashboard` and `--open` make the line harder to read and change nothing.
