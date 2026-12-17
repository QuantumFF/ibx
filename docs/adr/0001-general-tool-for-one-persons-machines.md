# A general tool for one person's Machines

ibx is for anyone who runs coding agents, so its code gives no Machine, Project or package manager special treatment. What one user needs becomes a setting that everyone can use. A Pool belongs to one person, and everyone with access to it is trusted, so there are no accounts, permissions or central server.

## Considered options

- **Teams from the start.** Rejected because it needs accounts, isolation between users, fair sharing and probably a central server before the first user gets any benefit.

## Consequences

- One person may use several Senders with the same Pool. A Sender can't assume it knows about every Run, so each Machine has to report its own.
- Each Run records who started it and from which Sender, which leaves room for sharing a Pool later.
