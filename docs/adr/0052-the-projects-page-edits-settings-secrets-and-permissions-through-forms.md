# The Projects page edits settings, Project Secrets and permissions through forms

Story 104 asks that a person edit Project settings, enter and delete Project Secrets, and see and change which Machines may have each Project's Withheld Files and Project Secrets, from the dashboard ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)). The Projects page in `internal/dashboard` does this with the functions the terminal commands use: `settings.SaveProjectFile` ([ADR 0016](0016-turning-on-a-project-is-recorded-on-the-sender.md)), `secrets.Store` ([ADR 0044](0044-project-secrets-ride-in-the-start-request-and-are-hidden-by-exact-value.md)), `permission.Store` and `checkoutsync.Withdraw` ([ADR 0023](0023-withheld-files-wait-for-a-permission-per-project-and-machine.md)).

## Which Projects the page lists

The dashboard runs in no Checkout, so `internal/known` keeps the roots of the Checkouts ibx has worked in, in `checkouts.json` in the Sender's state folder. `ibx run`, `ibx project`, `ibx settings`, `ibx approvals`, `ibx approve`, `ibx secret` and `ibx permission` add the Checkout they run in when it is new. The Approvals page lists the settings waiting in the same Checkouts ([ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md)). Listing looks each root up again and groups the Checkouts by Project, so a deleted Checkout drops off and a worktree joins its Project. Every change the page makes names a Project or a Checkout from that list, so a request can't make ibx write `ibx.toml` in some other folder.

## Settings

The page lists the Projects beside the one that is open, whose ID is in the address as `?project=`. The Checkouts come first, as rows of a table with those that wait for approval at the top, because they are what changes from day to day. Past eight, the rest fold behind a button, since a Project can have a dozen. Permissions and Project Secrets are set once and sit below them. Each Checkout shows whether its settings are saved, approved or waiting, from `settings.Trust`, and gets an editor holding its `ibx.toml`, because worktrees on different branches can hold different versions. The editor opens on demand, or at once when the Project has a single Checkout, and stays mounted while closed, so typed text survives. Save works once the text differs from the file, and Discard puts the file's text back. Saving posts the Checkout and the editor's text to `/api/projects/settings`, which goes through `settings.SaveProjectFile`, so the file counts as saved by ibx and is checked with the same rules as `ibx project save`. Browsers can send a text area's line breaks as CRLF; the server turns them back into LF before saving. A file that fails the check is not written: the action answers 409 with the reason, which shows under the editor, and the editor keeps the person's text and is marked invalid.

## Project Secrets

The page lists the Project Secrets the settings of any of the Project's Checkouts name, and whether the keyring holds each, as `ibx secret list` does. A form with a password field saves one through `/api/projects/secrets/set`, and a button deletes a saved one. A Project Secret the settings name but the keyring lacks has a "Set value" button, which opens the form in its row, and "Add" opens one for any other name. The form isn't on the page until then, since most visits don't need it. A value goes from the form to the keyring and nowhere else: the request carries it in its JSON body, never in the address; the page, the JSON under `/api/` and the answers never contain it; the page empties the field as it sends, so a refused value has to be typed again; and the server logs no request bodies.

## Permissions

The page lists each Machine of the Pool with whether the Project is allowed there, and the Withheld Files each Checkout has, which the terminal shows before it asks. Each has a switch that posts to `/api/projects/permissions/allow` or `/withdraw`. Boxes with an Allow or Withdraw button each came first, and five of them outweighed everything else on the page. Withdrawing deletes the copies from every Mirror of the Project on that Machine with the same function as `ibx permission withdraw`, and says what it deleted. The terminal gives a permission only in an interactive terminal, and the page gives one, or saves a Project Secret, only when a terminal started the dashboard ([ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md)).

## Typed text and live data

The page follows `/api/projects` over the live stream ([ADR 0058](0058-the-dashboard-is-a-react-app-on-ui-sdk-with-shadcns-look-built-with-bun.md)), so a list redraws whenever a Checkout, a secret or a permission changes. The editors and the secret form are uncontrolled: the live data sets an editor's starting text, and once the person types, their text stays until they save it, even when the file changes on disk. Each Checkout's editor is keyed by its root, so it keeps its scroll and selection too. Each permission's switch is keyed by its Machine and keeps the focus when it turns.

## Considered options

- **Reading the Checkouts from the Run log.** Rejected because the page would read the whole log every 2 seconds, and a Project turned on that never ran a command would be missing.
- **Forms that post and redirect back, with the editors outside the live block.** They worked without JavaScript while the pages were server-rendered, and went with the move to the React app, where every action is JSON.
- **One editor per Project.** Rejected because Checkouts of one Project can hold different files.
