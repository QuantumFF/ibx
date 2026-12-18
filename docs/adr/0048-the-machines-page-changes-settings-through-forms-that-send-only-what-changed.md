# The Machines page changes settings through forms that send only what changed

Stories 98 to 100 ask that a person change every Machine setting, and add, pause, resume and remove Machines, from the dashboard ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)). The page at `/machines` does it with plain HTML forms that POST to `/machines`, so it works without JavaScript, and each action calls the same function as its terminal command: `machine.Settings` for `ibx machine set`, `pause` and `resume` ([ADR 0034](0034-machine-settings-change-through-the-helper.md)), `machine.Check` and `machine.Add` for `ibx machine add` ([ADR 0029](0029-adding-a-machine-checks-it-and-removing-it-deletes-ibxs-files.md)), `machine.Suggest` for `ibx machine suggest`, and `machine.Remove` and `machine.Forget` for `ibx machine remove`.

## Every setting, from the settings struct

`machine.Overview` asks every Machine's helper for its settings in parallel. The form has one field per entry of `helper.Settings.Values`, which now also gives the choices of a setting that takes a few values (true or false, or `When`) and a hint for one typed as text. A setting added to the struct appears on the page with no change to the dashboard.

Each field has a hidden twin holding the value the page showed. The server sends only the settings whose field differs from its twin, so saving one field doesn't overwrite a setting that another Sender changed after the page was drawn, and it doesn't write defaults into `settings.toml` that the person never chose.

## An offline Machine

When reading a Machine's settings fails, its card shows the reason, such as the message from ADR 0034 that the Machine is offline and its settings live on it, and no fields or Pause button. There is no copy to show. An offline Machine's card offers taking it out of the Pool, as `ibx machine remove --forget` does.

## Approval and confirmation

Checking a Machine shows `Report.Describe`, the same text as the terminal, with what ibx will install. The server holds the report in memory, keyed by the Machine's name, until the person presses Install or Don't add; an approval without a waiting report asks for a new check. Spec #3 lets approvals come from the dashboard as well as an interactive terminal; the page offers Install only when a terminal started the dashboard ([ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md)), so an agent is refused on both. Removing asks for a second press, since it deletes the Machine's Mirrors.

## What the page draws outside the live block

The result of an action goes in the status line, and the check or confirmation in the page's `still` block ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)), both drawn by the POST's answer, which the live block's next update would otherwise wipe. The Machines page loads its suggestions in `still` too, so `tailscale status` doesn't run on every update. The settings forms stay in the live block, which keeps what the person has typed in them through each update.

## Considered options

- **A form per setting.** Rejected because changing three settings would take three round trips and three page loads.
- **Redirecting after each POST.** Rejected because the result and the pending check would have to be kept on the server for the next GET; the answer draws them at once instead, and reloading asks the browser before it sends the form again.
- **Sending every field.** Rejected for the overwrite and default problems above.
