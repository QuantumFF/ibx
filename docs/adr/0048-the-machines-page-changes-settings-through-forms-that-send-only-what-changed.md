# The Machines page changes settings through forms that send only what changed

Stories 98 to 100 ask that a person change every Machine setting, and add, pause, resume and remove Machines, from the dashboard ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)). The page at `/machines` is in the React app ([ADR 0058](0058-the-dashboard-is-a-react-app-on-ui-sdk-with-shadcns-look-built-with-bun.md)): it reads `/api/machines/settings` over the live stream, and its settings form and Pause button post JSON to `/api/machines/settings` and `/api/machines/pause`, and adding and removing post JSON under `/api/machines/` too. Each action calls the same function as its terminal command: `machine.Settings` for `ibx machine set`, `pause` and `resume` ([ADR 0034](0034-machine-settings-change-through-the-helper.md)), `machine.Check` and `machine.Add` for `ibx machine add` ([ADR 0029](0029-adding-a-machine-checks-it-and-removing-it-deletes-ibxs-files.md)), `machine.Suggest` for `ibx machine suggest`, and `machine.Remove` and `machine.Forget` for `ibx machine remove`.

## Every setting, from the settings struct

`machine.Overview` asks every Machine's helper for its settings in parallel. The form has one field per entry of `helper.Settings.Values`, which now also gives the choices of a setting that takes a few values (true or false, or `When`) and a hint for one typed as text. The app names and groups the settings it knows, with a line on each, and draws the control that fits: a switch for true or false, a segmented control for `When`, a stepper for a number and a stepper with a unit for a duration. A setting added to the struct appears under Other, with its own name and hint, with no change to the dashboard. `paused` is left out of the form, because Pause and Resume at the top of the Machine change it, and two controls for one setting would disagree while an edit waits.

The page lists the Machines beside the one that is open, whose name is in the address as `?machine=`, and a phone shows one or the other. Every Machine's form stays mounted while another is open, so its unsaved edits survive the switch.

The form sends every field with the value the page showed and the value it compares against. The server sends the helper only the settings whose two values differ. So saving one field doesn't overwrite a setting that another Sender changed after the page was drawn, and it doesn't write defaults into `settings.toml` that the person never chose. The comparison stays on the server, as with the form's hidden twins before, so the request says what the person saw and the server decides what changed.

Every field is controlled, and the form keeps two records: the fields the person edited, and the fields the last saves sent, each with the value it sent and the value it compared against. A field shows its edit, else its saved value, else the stream's value. The form marks each edited field, counts the unsaved changes beside Save and Discard, and keeps that bar in view until they are saved. Save is disabled while nothing is edited. A save compares each field against its saved value, else the stream's value, so a second save right after the first compares against what the first one stored, even before the stream reports it. An edit is dropped when the person types or chooses back the value the field would show without it, and when the stream reports the edited value for a field with no saved value.

While a save is going, every field is read-only: every control takes `readOnly`, which keeps it focusable. Nothing typed during a save can be erased or lost. A save records what it sent from the moment it's pressed. When it answers with a problem, the form forgets what it sent and keeps the edits, so the person can save again, and shows the reason at the field it names, or above Save when it names none. When it answers without a problem, the form drops the edits that equal what it sent. This matters because the helper stores a value normalised, so a typed `10m` comes back as `10m0s` and would otherwise stay edited and be sent again on every save.

On every update from the stream, before or after the save answers, the form drops each saved field whose stream value differs from the value the save compared against. An update that still shows the value from before the save keeps the saved value, because the page may have read the Machine just before the helper wrote, and the field would flash back to the old value for one refresh as if the save were undone. A change from another Sender shows as soon as the stream reports it, even before the save answers. One case stays: when the helper normalises a value to what it already held, such as `10m` typed over `10m0s`, the stream sends no update, so the field shows `10m` until the setting next changes. The next save compares against `10m` and sends nothing for that field unless the person edits it.

So an edited field keeps what the person typed or chose through every update until it is saved, and an untouched one shows the stream's value. A field that kept the value from when the page was drawn would send it back on the next save, undoing what another Sender or `ibx machine set` changed meanwhile: a switch drawn before `ibx machine set` would undo it, and a number would undo a new `run_limit`.

## An offline Machine

When reading a Machine's settings fails, the page shows the reason, such as the message from ADR 0034 that the Machine is offline and its settings live on it, and no fields or Pause button. There is no copy to show. It offers Forget, as `ibx machine remove --forget` does, beside Remove, each with what it does. Remove can't be pressed there, since deleting the Mirrors needs the Machine to answer.

Removing a Machine fails while a Run is going there, so the dialog counts the Runs going and waiting and holds its button until none is going, instead of letting the person confirm and then refusing.

## Approval and confirmation

Checking a Machine shows what `Report.Describe` prints in the terminal, as rows: what ibx found, and what it will install and where, from `Report.Install`. The server holds the report in memory, keyed by the Machine's name, until the person presses Install or Don't add; an approval without a waiting report asks for a new check. Spec #3 lets approvals come from the dashboard as well as an interactive terminal; the page offers Install only when a terminal started the dashboard ([ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md)), so an agent is refused on both. Removing asks first in ui-sdk's alert dialog, since it deletes the Machine's Mirrors; the server takes the request as confirmed, because only the dialog sends it.

## What the page draws outside the live data

The result of an action goes in the status line, except that a refused save or check shows at the form. The check is the answer to `/api/machines/check`, `api.MachineCheck`, which the page keeps until the person installs, declines or checks again: the live stream has nothing to show for it, and a dashboard without a terminal keeps no check on the server at all. The page loads its suggestions once from `/api/machines/suggestions` rather than over the stream, so `tailscale status` doesn't run every 2 seconds.

## Considered options

- **A form per setting.** Rejected because changing three settings would take three round trips and three page loads.
- **Keeping every check on the server and streaming it.** Rejected because a check from a dashboard without a terminal, or one with problems, would have nothing to end it but another action.
- **Changing every field the form sends.** Rejected for the overwrite and default problems above.
