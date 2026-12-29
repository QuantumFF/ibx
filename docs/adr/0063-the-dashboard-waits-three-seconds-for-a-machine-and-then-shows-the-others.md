# The dashboard waits 3 seconds for a Machine and then shows the others

A page reads every Machine at once and shows nothing until all of them have answered. A Machine that is off or asleep took 10 seconds to fail, the connection timeout of `ssh`, and the Pool page read the Machines and then the Queue, so it stayed empty for 20 seconds and was that far behind on every refresh. When a Machine went to sleep while its shared connection ([ADR 0028](0028-runs-share-one-ssh-connection-per-machine.md)) was open, `ssh` noticed only after 2 minutes, and the page kept saying the Machine could take Runs.

The dashboard now asks through `answers.Latest`:

- A read waits up to 3 seconds for a Machine, and then says it gave no answer. The question goes on in the background, because its answer may still come: a Machine that gets a new helper over a slow link needs longer.
- A question that is still open isn't asked again. The Pool page and the Queue page share it, so a Machine that hangs has one `ssh` waiting for each thing asked, however often the pages refresh.
- After a failure, or an answer that took longer than 3 seconds, the next read shows that result at once and asks again in the background. Only the first read waits. A Machine that always answers slowly therefore keeps its badge, and one that then goes silent keeps it for up to a minute.
- Such a result is forgotten after a minute, so a page opened hours later doesn't begin with an old failure.

A Machine that comes back shows within two refreshes of the open question's end. That takes up to 10 seconds for a new connection, and up to 2 minutes when a shared connection hung and doesn't recover with the Machine.

The Sender is always waited for, since no network is in between.

`ibx status`, `ibx queue` and `ibx output`, and the dashboard's `/api/output`, which gives a Run's whole output, still wait for every Machine. They answer once and can't correct themselves on the next refresh. Buttons that act on a Machine wait as well, because an action must report what happened. `/api/machines` keeps the 3-second limit, because it gives the Machines as the pages show them.

## Considered options

- **A shorter `ConnectTimeout` for the dashboard.** Rejected because it doesn't apply to a shared connection that hangs, and a slow link would never connect.
- **Sending each Machine to the page as it answers.** Rejected because the Pool's totals need all of them, and each page would need its own way to put the parts together.
- **Showing a silent Machine's last readings.** Rejected because the page would say it can take Runs when it can't.
