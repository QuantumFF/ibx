# The dashboard gives approvals only when a terminal started it, and lists every Project's

Story 103 lets a person approve or refuse waiting `sudo` commands and cloned Project settings on the dashboard, so agents aren't blocked for long. The spec allows approvals only from the dashboard or an interactive terminal (story 110). The Approvals page in `internal/dashboard` uses the same list and the same grants as `ibx approve` ([ADR 0024](0024-a-person-approves-project-settings-in-a-terminal.md)).

## Only a dashboard started in a terminal approves

An agent can run `ibx dashboard` too: it prints the opening link, and a program with that link can send the page's requests. So the dashboard gives approvals only when `ibx dashboard` started with standard input on a terminal, the same test `ibx approve` makes. Otherwise the page lists what waits, without buttons, says how to approve, and answers an approval request with 403. An agent's commands don't run in a terminal, so it can't approve by mistake through the dashboard any more than through `ibx approve`. As in ADR 0024, this protects against mistakes, not against an agent that sets out to fake a terminal.

## Every Project's settings

`ibx approvals` shows the settings of the Checkout it runs in, but the dashboard runs in no Checkout. Each Project's record ([ADR 0016](0016-turning-on-a-project-is-recorded-on-the-sender.md)) therefore keeps the roots of the Checkouts where ibx found its settings waiting. Anything that checks the settings records the Checkout: a Run about to start a Setup Script, `ibx settings`, `ibx project status` and `ibx approvals`. A Checkout that ibx never looked at has nothing that waits on it, since no Run needed its settings. The page reads every record and asks each listed Checkout again, so a Checkout that was deleted or whose settings were approved drops off. Every worktree holding the same file shares one approval, so the list shows it once.

Settings approvals were named by the file's hash alone, so two Projects with the same `ibx.toml` would share a name on this page; the name now hashes the Project's ID with it.

## The password after a `sudo` approval

In the terminal, approving a `sudo` command asks for the Machine's password right away when `sudo` there needs one and the keyring doesn't hold it ([ADR 0041](0041-sudo-commands-wait-for-approval-and-the-password-reaches-sudo-through-askpass.md)). The page does the same with a form: a password field, the risk text of [ADR 0006](0006-sudo-passwords-in-the-keyring.md) beside it, and a "Save it in my keyring" box that starts checked. ibx checks the password on the Machine before saving it, and a wrong one asks again. "Not now" saves nothing, as declining does in the terminal. When the keyring can't be used, the page shows no form and says so: a password typed there couldn't reach a later Run anyway. The server holds the open questions in memory, so a reload keeps them and closing the dashboard drops them.

## Refusing

In the terminal, refusing leaves the approval waiting. The page does the same by having no refuse button: it says that an approval left alone keeps waiting and nothing that needs it runs. A button that changed nothing would suggest it did.

## Considered options

- **A refuse button that removes the approval from the list.** Rejected because the next Run adds a `sudo` command again and settings waiting are worked out from the file, so the approval would come back, and the terminal has no such action.
- **A separate file listing every Checkout ibx has seen.** Rejected because the Project's record already exists per Project and is where settings approvals are kept.
- **Reading the Checkouts from the Run log.** Rejected because `ibx settings` and `ibx approvals` write no log entry, and the page would read the whole log every 2 seconds.
- **Asking for the `sudo` password on a page of its own.** Rejected because a page outside the live stream would let the dashboard stop while the person types.
