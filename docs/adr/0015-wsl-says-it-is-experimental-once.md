# Inside WSL, ibx says once that WSL is experimental

WSL often has no keyring, so ibx may ask for secrets on every Run. A helper inside WSL may not see the load or battery of Windows itself, so Availability Rules may be wrong there. ibx still runs inside WSL, and the first time it runs there it prints an `ibx: ` line that says so.

ibx is inside WSL when `WSL_DISTRO_NAME` is set or `/proc/sys/kernel/osrelease` contains `microsoft`. WSL sets the variable in every shell. The kernel name covers WSL 1 and WSL 2 when the variable is lost, for example under `sudo`.

After printing the notice, ibx writes `wsl-notice-shown` in its state folder ([ADR 0008](0008-development-builds-have-their-own-folders.md)) and stays quiet while the file exists. When it can't write the file, it prints the notice again next time rather than fail. `ibx helper` never prints it, because it runs on a Machine for a Sender, and no person reads its output.

## Considered options

- **Print the notice on every command.** Rejected because agents read standard error, and a line on every Run would clutter each result.
- **Refuse to run inside WSL.** Rejected because most of ibx works there.
