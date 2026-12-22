# ibx

ibx runs heavy commands from coding agents on a person's own computers and chooses the computer for each one by load.

## Language

### Computers

**Machine**:
A computer that ibx can run commands on. It may be owned or rented, and the computer the agent works on is a Machine too.
_Avoid_: Host, node, worker, server, box

**Pool**:
All the Machines one person has added.
_Avoid_: Cluster, fleet

**Sender**:
The Machine a Run was started from, where the agent and the real Checkout are. One Pool can have several Senders.
_Avoid_: Client, local machine, origin

**Linked Provider**:
A cloud account in which ibx is allowed to create and delete Machines.
_Avoid_: Cloud, backend

**Availability Rule**:
A condition on a Machine that decides when it may take Runs, such as "only when plugged in" or "only after ten idle minutes".
_Avoid_: Policy, schedule, constraint

**Paired Device**:
A browser, on a phone or a computer, that a person has allowed to use a Sender's dashboard until they remove it.
_Avoid_: Client, session, device

**Paused**:
The state of a Machine that a person has stopped from taking new Runs, whatever its Availability Rules say.
_Avoid_: Disabled, drained, off

**Run Environment**:
The Bash lines a Machine reads before each Run and Setup Script there, such as folders to put on `PATH`. Each Machine has its own.
_Avoid_: Profile, env file, shell setup

### Builds

**Edge Build**:
The newest build of ibx from `main`, published after each merge that passes its checks. `ibx update` installs it.
_Avoid_: Nightly, canary, snapshot

### Work

**Project**:
A git repository that has been turned on for ibx, with its own settings.
_Avoid_: Repo, workspace

**Setup Script**:
The saved steps that prepare a Machine for a Project. A Project's own Setup Script prepares each of its Mirrors, such as by installing its dependencies; a shared one installs tools that several Projects use, once per Machine. An agent writes it once and ibx replays it.
_Avoid_: Provisioning, bootstrap, install step

**Checkout**:
One working copy of a Project on the Sender, uncommitted changes included. A git worktree is a Checkout.
_Avoid_: Workspace, tree

**Mirror**:
A copy of a Checkout on another Machine, kept up to date by ibx.
_Avoid_: Clone, replica, cache

**Withheld File**:
A file in a Checkout that ibx won't copy to a Machine until a person allows it there, such as `.env`.
_Avoid_: Secret, ignored file, excluded file

**Project Secret**:
A named value, such as a database address, that a person enters once and ibx gives to Runs on the Machines they allow.
_Avoid_: Credential, environment variable, token

**Run**:
One command that ibx executes for one Checkout, with its output, exit code and changed files.
_Avoid_: Job, task, build

**Session**:
One conversation with a coding agent, such as a T3 Code thread or a Claude Code session. Every command the agent starts belongs to it.
_Avoid_: Chat, conversation, thread (except in the name "T3 Code thread")

**Local Command**:
A command a Session started on its own computer outside ibx, because Routing kept it there or didn't take it for a heavy one.
_Avoid_: Local run, external process

**Part**:
One share of a Run that is split across Machines.
_Avoid_: Shard, slice

**Repeatable**:
Describes a command the Project says is safe to run twice. Only a Repeatable Run starts again on another Machine when its own is lost or a program the Machine lists starts there.
_Avoid_: Idempotent, retryable

**Rejoin**:
To pick up a Run that the agent stopped waiting for, by sending the same command again with no files changed.
_Avoid_: Reattach, resume, retry

**Queue**:
The Runs waiting for a Machine with room.
_Avoid_: Backlog

**Routing**:
Sending an agent's command to ibx without the agent asking for it.
_Avoid_: Offloading, interception, hijacking
