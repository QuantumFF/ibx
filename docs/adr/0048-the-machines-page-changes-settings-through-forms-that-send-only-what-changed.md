# The Machines page changes settings through forms that send only what changed

Stories 98 to 100 ask that a person change every Machine setting, and add, pause, resume and remove Machines, from the dashboard ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)). The page at `/machines` is in the React app ([ADR 0058](0058-the-dashboard-is-a-react-app-on-ui-sdk-with-shadcns-look-built-with-bun.md)): it reads `/api/machines/settings` over the live stream, and its settings form and Pause button post JSON to `/api/machines/settings` and `/api/machines/pause`, and adding and removing post JSON under `/api/machines/` too. Each action calls the same function as its terminal command: `machine.Settings` for `ibx machine set`, `pause` and `resume` ([ADR 0034](0034-machine-settings-change-through-the-helper.md)), `machine.Check` and `machine.Add` for `ibx machine add` ([ADR 0029](0029-adding-a-machine-checks-it-and-removing-it-deletes-ibxs-files.md)), `machine.Suggest` for `ibx machine suggest`, and `machine.Remove` and `machine.Forget` for `ibx machine remove`.

## Every setting, from the settings struct

`machine.Overview` asks every Machine's helper for its settings in parallel. The form has one field per entry of `helper.Settings.Values`, which now also gives the choices of a setting that takes a few values (true or false, or `When`) and a hint for one typed as text. A setting added to the struct appears on the page with no change to the dashboard.

The form sends every field with the value the page showed beside it, which is the live stream's latest value, and the server sends only the settings whose value differs from it. So saving one field doesn't overwrite a setting that another Sender changed after the page was drawn, and it doesn't write defaults into `settings.toml` that the person never chose. The comparison stays on the server, as with the form's hidden twins before, so the request says what the person saw and the server decides what changed.

Every field is controlled, and the form keeps only the fields the person edited. It drops one when the person types or chooses back the value the field would show without it, when the stream reports the edited value, and when a save that sent it answers without a problem. The last case matters because the helper stores a value normalised, so a typed `10m` comes back as `10m0s` and would otherwise stay edited and be sent again on every save.

A save keeps the values it sent from the moment it's pressed until the stream's next update after it answers without a problem, and forgets them at once when it fails. A field with no edit shows that saved value in the meantime, so a saved field doesn't flash back to the old value for up to one refresh, as if the save were undone. Typing the old value back while a save is going counts as an edit, because the field then shows the saved value, so it isn't lost when the save answers.

So an edited field keeps what the person typed or chose through every update until it is saved, and an untouched one shows the stream's value. A field that kept the value from when the page was drawn would send it back on the next save, undoing what another Sender or `ibx machine set` changed meanwhile: a Select drawn before a Pause would undo the Pause, and a text field would undo a new `run_limit`.

## An offline Machine

When reading a Machine's settings fails, its card shows the reason, such as the message from ADR 0034 that the Machine is offline and its settings live on it, and no fields or Pause button. There is no copy to show. Its card offers taking it out of the Pool, as `ibx machine remove --forget` does.

## Approval and confirmation

Checking a Machine shows `Report.Describe`, the same text as the terminal, with what ibx will install. The server holds the report in memory, keyed by the Machine's name, until the person presses Install or Don't add; an approval without a waiting report asks for a new check. Spec #3 lets approvals come from the dashboard as well as an interactive terminal; the page offers Install only when a terminal started the dashboard ([ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md)), so an agent is refused on both. Removing asks first in ui-sdk's alert dialog, since it deletes the Machine's Mirrors; the server takes the request as confirmed, because only the dialog sends it.

## What the page draws outside the live data

The result of an action goes in the status line. The check is the answer to `/api/machines/check`, `api.MachineCheck`, which the page keeps until the person installs, declines or checks again: the live stream has nothing to show for it, and a dashboard without a terminal keeps no check on the server at all. The page loads its suggestions once from `/api/machines/suggestions` rather than over the stream, so `tailscale status` doesn't run every 2 seconds.

## Considered options

- **A form per setting.** Rejected because changing three settings would take three round trips and three page loads.
- **Keeping every check on the server and streaming it.** Rejected because a check from a dashboard without a terminal, or one with problems, would have nothing to end it but another action.
- **Changing every field the form sends.** Rejected for the overwrite and default problems above.
