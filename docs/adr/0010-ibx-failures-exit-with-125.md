# ibx's own failures exit with 125 and an `ibx: ` message

An agent sends a command as `ibx run '<command>'`. ibx joins the arguments after `run` with spaces, as `ssh` does, and `bash` runs the result. The agent gets the command's standard output, standard error and exit code, as if the command had run locally. A command stopped by a signal exits with 128 plus the signal's number, as in a shell.

When ibx itself fails, for example when it can't reach the Machine or the Pool is empty, it exits with 125. Every message from ibx goes to standard error and starts with `ibx: `. An agent can treat 125 together with a last line that starts with `ibx: ` as a failure of ibx, not of its tests. Usage errors use 125 as well.

No exit code is safe from every command, because a command may exit with any number from 0 to 255. 125 is rarely used, and `docker run` and `podman run` use it for the same purpose. The prefix on the message tells the rest apart.

A Run whose Machine is lost and that isn't Repeatable exits with 122 and an `ibx: ` message that it may have partly finished ([ADR 0036](0036-a-lost-repeatable-run-starts-again-on-another-machine.md)). That is neither a failure of the command nor one of ibx: the command may have done some of its work, and the agent has to look before it sends it again. A code of its own lets the agent tell it from 125 without reading the message. 122 sits beside 125 in the range that few commands use, and no common tool gives it a meaning; 124 was left out because `timeout` uses it, and agents run commands under `timeout`.

Outside a git repository, ibx runs the command on the Sender, says so in one `ibx: ` line, and returns the command's own exit code. Agents should not have to work out whether ibx fits before they call it.

## Considered options

- **255, as the Bash version used.** Rejected because `ssh` uses 255 for its own failures.
- **2.** Rejected because many tools use 2 for a usage error or a failed test run.
- **126 or 127.** Rejected because shells use them for a command that can't run or wasn't found.
