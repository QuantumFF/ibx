# `sudo` passwords are saved in the keyring by default

Setup Scripts sometimes need `sudo` on a Machine. ibx asks for a Machine's password once and saves it in the Sender's system keyring unless the person declines, so later approvals take one click in the dashboard. Each new `sudo` command still needs approval.

While the keyring is unlocked, any program running as the person can usually read the password, agents included. An agent that looked for it could use `sudo` without asking. We accept this because approvals exist to prevent mistakes, not to stop a hostile agent that already runs as the person.

## Considered options

- **Saving is off by default.** Safer, but people would type passwords again and again, and the dashboard couldn't complete an approval alone.
- **Never save.** Rejected for the same reasons.

## Consequences

- The prompt has to explain the risk where the person decides.
- Without a keyring, ibx asks each time. It never saves a password in a plain file.
