# The Machines page changes settings through forms that send only what changed

Stories 98 to 100 ask that a person change every Machine setting, and add, pause, resume and remove Machines, from the dashboard ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)). The page at `/machines` is in the React app ([ADR 0058](0058-the-dashboard-is-a-react-app-on-ui-sdk-with-shadcns-look-built-with-bun.md)): it reads `/api/machines/settings` over the live stream, and its settings form and Pause button post JSON to `/api/machines/settings` and `/api/machines/pause`. Adding and removing Machines are still plain HTML forms on a server-rendered page at `/machines/manage`, which the app's page links to, until they move into the app too. Each action calls the same function as its terminal command: `machine.Settings` for `ibx machine set`, `pause` and `resume` ([ADR 0034](0034-machine-settings-change-through-the-helper.md)), `machine.Check` and `machine.Add` for `ibx machine add` ([ADR 0029](0029-adding-a-machine-checks-it-and-removing-it-deletes-ibxs-files.md)), `machine.Suggest` for `ibx machine suggest`, and `machine.Remove` and `machine.Forget` for `ibx machine remove`.

## Every setting, from the settings struct

`machine.Overview` asks every Machine's helper for its settings in parallel. The form has one field per entry of `helper.Settings.Values`, which now also gives the choices of a setting that takes a few values (true or false, or `When`) and a hint for one typed as text. A setting added to the struct appears on the page with no change to the dashboard.

The form sends every field with the value the page showed beside it, which is the live stream's latest value, and the server sends only the settings whose value differs from it. So saving one field doesn't overwrite a setting that another Sender changed after the page was drawn, and it doesn't write defaults into `settings.toml` that the person never chose. The comparison stays on the server, as with the form's hidden twins before, so the request says what the person saw and the server decides what changed.

A text field is uncontrolled, so it keeps what the person typed through every update, while an untouched one follows the stream. A field with a few values is ui-sdk's Select, which only follows the stream when it is controlled, so it shows the person's choice until the stream reports that value, and the stream's value otherwise. Without that, a Select drawn before a Pause would still show the old value and saving would undo the Pause.

## An offline Machine

When reading a Machine's settings fails, its card shows the reason, such as the message from ADR 0034 that the Machine is offline and its settings live on it, and no fields or Pause button. There is no copy to show. Its card on `/machines/manage` offers taking it out of the Pool, as `ibx machine remove --forget` does.

## Approval and confirmation

Checking a Machine shows `Report.Describe`, the same text as the terminal, with what ibx will install. The server holds the report in memory, keyed by the Machine's name, until the person presses Install or Don't add; an approval without a waiting report asks for a new check. Spec #3 lets approvals come from the dashboard as well as an interactive terminal; the page offers Install only when a terminal started the dashboard ([ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md)), so an agent is refused on both. Removing asks for a second press, since it deletes the Machine's Mirrors.

## What the page draws outside the live data

The result of an action goes in the status line. On the server-rendered page, the check or confirmation goes in the page's `still` block ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)), drawn by the POST's answer, which the live block's next update would otherwise wipe, and the page loads its suggestions in `still` too, so `tailscale status` doesn't run on every update.

## Considered options

- **A form per setting.** Rejected because changing three settings would take three round trips and three page loads.
- **Redirecting after each POST on the server-rendered page.** Rejected because the result and the pending check would have to be kept on the server for the next GET; the answer draws them at once instead, and reloading asks the browser before it sends the form again.
- **Changing every field the form sends.** Rejected for the overwrite and default problems above.
