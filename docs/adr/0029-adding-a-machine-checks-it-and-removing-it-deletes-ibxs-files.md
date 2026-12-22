# Adding a Machine checks it first, and removing it deletes ibx's files there

`ibx machine add NAME` connects to the Machine, checks it, shows what it found and what ibx will install, and asks a person before it installs anything. `ibx machine remove NAME` deletes what ibx put on the Machine and everything the Sender keeps about it. Both live in `internal/machine`, so the dashboard can run the same check and the same install.

## The check

The check reads, over the person's `ssh`:

- the system and processor from `uname`, which decide the helper's build ([ADR 0009](0009-the-sender-talks-to-the-helper-in-frames.md));
- whether `bash`, `rsync` and `base64` are there, since every Run uses them;
- the free disk where the Mirrors go, and the memory.

Disk and memory come from `/proc/meminfo` and `df -Pk`, which the Sender parses in `internal/readings`, because no helper is on the Machine yet. A test build also reads the Machine's `test-readings.json`, as [ADR 0020](0020-machine-readings-come-from-one-place.md) describes, so tests can choose the numbers the person sees.

A missing tool, a system other than Linux, a processor with no helper build, or too little disk for the helper stops the add with every problem named. An unreachable Machine stops it with ssh's reason. In each case the Machine stays out of the Pool, and ibx has written nothing to it.

## Approval

The person agrees in an interactive terminal, under the same rule as [ADR 0024](0024-a-person-approves-project-settings-in-a-terminal.md): an agent's command has no terminal, so it sees the check and a message naming the command its person runs, and nothing is installed. The check and the install are two calls, `machine.Check` and `machine.Add`, so the dashboard can show the check and install only after its own approval.

## The test command

After installing the helper, ibx asks it for its Runs, which goes through the frame protocol over SSH, and runs the helper's `ibx version`, whose output it shows. That proves the helper runs on that processor and answers, without making a Mirror. The Machine joins the Pool only after the test passes; when it fails, ibx deletes a helper it has just copied.

## Removing

Removing deletes, on the Machine, the mirror folder, the helpers folder, and the Mirror records, Runs, Machine settings with their lock files, the Run Environment ([ADR 0055](0055-a-machines-run-environment-is-a-bash-file-on-it-sourced-before-each-run.md)) and test readings in the Machine's state folder, then the state folder if it is empty. It deletes named folders, never the whole state folder, because when the Sender is also a Machine both use the same state folder. It refuses while a Run is going there.

On the Sender it drops the Machine from the Pool and deletes its list of sent Mirrors ([ADR 0021](0021-the-helper-deletes-old-mirrors.md)), its sync records ([ADR 0019](0019-files-come-back-by-comparing-with-the-last-sync.md)), its Rejoin records ([ADR 0027](0027-rejoin-finds-the-run-through-a-record-on-the-sender.md)), its record of a stalled copy ([ADR 0059](0059-a-run-whose-copy-fails-goes-elsewhere-and-the-sender-takes-it-when-nothing-else-is-reachable.md)) and every permission given for it ([ADR 0023](0023-withheld-files-wait-for-a-permission-per-project-and-machine.md)), then closes the shared connection ([ADR 0028](0028-runs-share-one-ssh-connection-per-machine.md)).

A Machine that can't be reached keeps its place in the Pool, and the error names `ibx machine remove --forget NAME`, which does only the Sender's part and says the Machine's files stay.

## Considered options

- **Running the helper from a temporary folder to read disk and memory.** Rejected because it copies the helper before the person agrees.
- **A real Run as the test.** Rejected because a Run needs a Checkout and leaves a Mirror and a record behind.
- **Removing an unreachable Machine at once.** Rejected because its Mirrors would stay unnoticed; `--forget` makes the person choose that.

## Consequences

- Adding needs a person at a terminal, so tests add Machines through `harness.Sender.AddMachine`, which answers the question in a pseudo-terminal.
- Removing a Machine that another Sender also uses deletes that Sender's Mirrors too; its next Run copies them again in full.
- Removing installs the current helper first when the Machine has another version, to ask it for its Runs.
