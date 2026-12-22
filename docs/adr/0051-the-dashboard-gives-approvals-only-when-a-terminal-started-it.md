# The dashboard gives approvals only when a terminal started it

The rule that only a dashboard started in a terminal approves will be replaced by [ADR 0057](0057-the-dashboard-is-a-background-service-that-paired-devices-reach-over-tailscale.md): a Paired Device approves, and pairing needs a terminal.

Story 103 lets a person approve or refuse waiting `sudo` commands and cloned Project settings on the dashboard, so agents aren't blocked for long. The spec allows approvals only from the dashboard or an interactive terminal (story 110). The Approvals page in `internal/dashboard` uses the same list and the same grants as `ibx approve` ([ADR 0024](0024-a-person-approves-project-settings-in-a-terminal.md)).

## Only a dashboard started in a terminal approves

An agent can run `ibx dashboard` too: it prints the opening link, and a program with that link can send the page's requests. So the dashboard gives approvals only when `ibx dashboard` started with standard input on a terminal, the same test `ibx approve` makes. Otherwise the page lists what waits, without buttons, shows the `ibx approve` command under each one, and answers an approval request with 403. An agent's commands don't run in a terminal, so it can't approve by mistake through the dashboard any more than through `ibx approve`. As in ADR 0024, this protects against mistakes, not against an agent that sets out to fake a terminal.

The same holds for every other action whose terminal command runs only in an interactive terminal: giving a permission (`ibx permission allow`), saving a Project Secret (`ibx secret set`) and adding a Machine (`ibx machine add`). A dashboard started without one hides those buttons and forms, says which command to run instead, and answers their requests with 403. Checking a Machine still works there, since it installs nothing. Withdrawing a permission, deleting a Project Secret and changing Machine settings need no terminal, on the page or in the terminal.

The React app learns which kind of dashboard it is from `GET /api/dashboard`, which answers `{"terminal": true}` or `false`, once per page load: it can't change while the server runs. The server refuses the action by itself, in `inTerminal` around the action's handler, so the app hiding a button is for the person, not the guard.

## Every Project's settings

`ibx approvals` shows the settings of the Checkout it runs in, but the dashboard runs in no Checkout. It asks every Checkout ibx knows on this Sender, the same list the Projects page shows ([ADR 0052](0052-the-projects-page-edits-settings-secrets-and-permissions-through-forms.md)): `internal/known` keeps the roots in `checkouts.json`, and `ibx run`, `ibx project`, `ibx settings`, `ibx approvals` and the other commands that work in a Checkout add it. A Run that waits for its settings has gone through `ibx run`, so its Checkout is known. Listing looks each root up again, so a Checkout that was deleted drops off, and asks each for its settings, so one whose settings were approved drops off too. Every worktree holding the same file shares one approval, so the list shows it once.

Settings approvals were named by the file's hash alone, so two Projects with the same `ibx.toml` would share a name on this page; the name now hashes the Project's ID with it.

## Which Project asks

A card's title names the Project, such as "storefront's Setup Script wants to run sudo", because approving gives root and the person may have several Projects at work. `sudo.json` keeps the Project that first waited for a command. An approval still covers the command for every Project on that Machine, as in [ADR 0041](0041-sudo-commands-wait-for-approval-and-the-password-reaches-sudo-through-askpass.md), and an entry written before this has no Project, so its title says "The Project's Setup Script".

## The password after a `sudo` approval

In the terminal, approving a `sudo` command asks for the Machine's password right away when `sudo` there needs one and the keyring doesn't hold it ([ADR 0041](0041-sudo-commands-wait-for-approval-and-the-password-reaches-sudo-through-askpass.md)). The page does the same with a form: a password field, the risk text of [ADR 0006](0006-sudo-passwords-in-the-keyring.md) beside it, and a "Save it in my keyring" box that starts checked. It repeats which Project asked and the approved command, since the approval itself has left the page by then. ibx checks the password on the Machine before saving it, and a wrong one asks again. "Not now" saves nothing, as declining does in the terminal. When the keyring can't be used, the page shows no form and says so: a password typed there couldn't reach a later Run anyway. The server holds the open questions in memory, so a reload keeps them and closing the dashboard drops them.

## Refusing

In the terminal, refusing leaves the approval waiting. The page does the same by having no refuse button: it says that an approval left alone keeps waiting and nothing that needs it runs. A button that changed nothing would suggest it did.

## Considered options

- **A refuse button that removes the approval from the list.** Rejected because the next Run adds a `sudo` command again and settings waiting are worked out from the file, so the approval would come back, and the terminal has no such action.
- **Keeping the Checkout roots in each Project's record ([ADR 0016](0016-turning-on-a-project-is-recorded-on-the-sender.md)), written when ibx finds settings waiting.** Rejected because the Projects page needs the same list of Checkouts, including those whose settings don't wait, and one list serves both pages.
- **Reading the Checkouts from the Run log.** Rejected because `ibx settings` and `ibx approvals` write no log entry, and the page would read the whole log every 2 seconds.
- **Asking for the `sudo` password on a page of its own.** Rejected because a page outside the live stream would let the dashboard stop while the person types.
