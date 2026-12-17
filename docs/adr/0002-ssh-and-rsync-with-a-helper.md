# SSH and rsync, with a helper on each Machine

ibx reaches Machines with the user's own `ssh` and copies files with `rsync`. It doesn't open its own network port or define its own protocol. People already have SSH keys, host checks and VPN routes set up, and ibx inherits all of them. A small helper on each Machine owns the running command, because a command started directly over SSH stops when the connection drops.

## Considered options

- **A service with its own protocol.** Rejected because ibx would have to handle keys, encryption and open ports itself. In the Bash version, a reused SSH connection took about 70 ms and an almost unchanged sync took 110 to 240 ms, against a median Run of 9 s.
