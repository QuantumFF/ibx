# Each Machine keeps its own settings

A Machine's Availability Rules, limits and Paused state are stored on that Machine, not on the Sender. One person may use several Senders with the same Pool, and there is no central server, so this is the only place where every Sender sees the same settings.

## Consequences

- Nobody can change a Machine's settings while it is offline.
- The dashboard edits another Machine's settings over SSH.
- Each Sender keeps its own list of the Machines in the Pool.
