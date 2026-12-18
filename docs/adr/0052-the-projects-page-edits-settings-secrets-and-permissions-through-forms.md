# The Projects page edits settings, Project Secrets and permissions through forms

Story 104 asks that a person edit Project settings, enter and delete Project Secrets, and see and change which Machines may have each Project's Withheld Files and Project Secrets, from the dashboard ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)). The Projects page in `internal/dashboard` does this with the functions the terminal commands use: `settings.SaveProjectFile` ([ADR 0016](0016-turning-on-a-project-is-recorded-on-the-sender.md)), `secrets.Store` ([ADR 0044](0044-project-secrets-ride-in-the-start-request-and-are-hidden-by-exact-value.md)), `permission.Store` and `checkoutsync.Withdraw` ([ADR 0023](0023-withheld-files-wait-for-a-permission-per-project-and-machine.md)).

## Which Projects the page lists

The dashboard runs in no Checkout, so `internal/known` keeps the roots of the Checkouts ibx has worked in, in `checkouts.json` in the Sender's state folder. `ibx run`, `ibx project`, `ibx settings`, `ibx approvals`, `ibx approve`, `ibx secret` and `ibx permission` add the Checkout they run in when it is new. The Approvals page lists the settings waiting in the same Checkouts ([ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md)). Listing looks each root up again and groups the Checkouts by Project, so a deleted Checkout drops off and a worktree joins its Project. Every change the page makes names a Project or a Checkout from that list, so a request can't make ibx write `ibx.toml` in some other folder.

## Settings

Each Checkout gets an editor holding its `ibx.toml`, because worktrees on different branches can hold different versions. Saving goes through `settings.SaveProjectFile`, so the file counts as saved by ibx and is checked with the same rules as `ibx project save`. Browsers send a text area's line breaks as CRLF; the page turns them back into LF before saving. A file that fails the check is not written: the page answers 422 with the reason at the top and the person's text still in the editor.

## Project Secrets

The page lists the Project Secrets the settings of any of the Project's Checkouts name, and whether the keyring holds each, as `ibx secret list` does. A form with a password field saves one, and a button deletes a saved one. A value goes from the form to the keyring and nowhere else: the page, the JSON under `/api/` and the messages after saving never contain it, a refused form comes back without it, and the server logs no request bodies.

## Permissions

The page lists each Machine of the Pool with whether the Project is allowed there, and the Withheld Files each Checkout has, which the terminal shows before it asks. Allow and Withdraw are buttons. Withdrawing deletes the copies from every Mirror of the Project on that Machine with the same function as `ibx permission withdraw`, and says what it deleted. The terminal gives a permission only in an interactive terminal, and the page gives one, or saves a Project Secret, only when a terminal started the dashboard ([ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md)).

## Forms outside the live block

The live block ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)) is replaced whenever its rendering changes. The Projects page keeps the editors and the secret form in the layout's `still` block above it, which only a page load draws, so a text area keeps its scroll and selection as well as its text, and the lists with their buttons in the live block, where a button keeps the focus through an update by its `id`.

Each form posts to the server, which answers with a redirect to the page and the outcome in the `notice` parameter, shown in the status line, so a reload doesn't send the form again. A refused change answers with the page itself, the reason in the status line as an alert and the person's text still in the editor.

## Considered options

- **Reading the Checkouts from the Run log.** Rejected because the page would read the whole log every 2 seconds, and a Project turned on that never ran a command would be missing.
- **Saving the settings through JavaScript and JSON.** Rejected because plain forms work without JavaScript and need no second copy of the markup.
- **One editor per Project.** Rejected because Checkouts of one Project can hold different files.
