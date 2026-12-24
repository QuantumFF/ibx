# Local Commands are found among the running programs

A person saw their computer at a load of 46 on 12 cores while `ibx status` said only that it was "in use". The cause was one T3 Code thread that had kept a browser test suite off ibx with `IBX_LOCAL`. The log had the reason but not the thread, and gave no sign that the suite was still going, because the hook logs a command before the agent starts it and never hears how it ends. Finding the thread took a walk through `/proc` by hand.

`ibx status` and the Pool page now list each Local Command with its Session, its reason, and the cores and memory it uses.

## The Session

Agents put their own ID in the environment of what they start: `T3CODE_THREAD_ID`, `CODEX_THREAD_ID` and `CLAUDE_CODE_SESSION_ID`. The first of these that is set names the Session. T3 Code's comes first because it runs the other agents, and its threads are what the person sees. A log entry takes the Session from ibx's own environment, or else from the `session_id` in the hook's message.

Only the ID is known, not the thread's title. ibx shows its first 8 characters, and the whole ID is in `ibx log --json` and in the page's tooltip.

## Finding the commands

The helper looks for them in each report, on every Machine, among the programs it reads for the Availability Rules anyway ([ADR 0040](0040-availability-rules-are-machine-settings-that-the-chooser-applies.md)).

- A program belongs to the Session in its environment, or else to its parent's. Chrome overwrites the memory its environment was in, so its processes show none.
- A Local Command is the topmost program of a Session, leaving out the agent itself, the sandbox it puts around a command (`bwrap` and Codex's helpers), and everything under one of ibx's supervisors. `ibx run` copying files for a Run isn't one either. For an agent's command that is the shell the agent started. Its CPU time includes children that ended, so a build made of short compiler calls counts in full.
- The name comes from the busiest program below the shell, since the shell's own arguments are the agent's wrapper.
- The cores are the CPU time spent since a sample at least 5 seconds old, or since the command started. The samples are the ones the idle rule keeps, and only the newest few hold these times, so the file stays small.
- One that uses less than 0.2 cores and less than 1 GiB is left out: every Session has language servers and waiting shells.
- The Session that uses the most cores comes first, with its commands together.

The reason is `IBX_LOCAL` from the command's environment. Without one, the Sender looks in the log, which also has the reasons Routing gives by itself. An entry matches when it has the same Session and its command is inside the shell's script. The agents quote the command in different ways, so both are compared without quotes, backslashes and spaces.

A daemon such as Gradle's outlives the command that started it and serves other Sessions. It is shown under the Session that started it, which is all its environment says.

## Considered options

- **A hook after the command.** It would give the log an end time. Rejected as the way to know what is running, because an agent that is killed or puts a command in the background never calls it, and it says nothing about cores or about commands Routing doesn't see.
- **Asking T3 Code for the thread's title.** Rejected because its database and API are its own and change with its releases.
- **Counting a Session as a whole.** Rejected because one Session can have a test suite and an emulator going, each with its own reason.
