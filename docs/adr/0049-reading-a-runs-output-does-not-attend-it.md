# Reading a Run's output does not attend it

Stories 101 and 105 ask that a person can stop a Run from the dashboard, read the output of a running or finished Run, and search past Runs to compare times and failures, and story 110 asks that the terminal can do each of these too. Stopping already exists as `ibx stop` ([ADR 0018](0018-runs-outlive-the-ssh-session.md)); the dashboard's Stop button calls the same `run.Stop`.

## Reading output

The helper has a `read` request beside `attach`. It reads the Run's stored output file from a byte offset, sends the standard output and standard error frames it holds at that moment, and ends with an answer that says whether the Machine keeps the Run, its command, whether it finished, its result if it did, and the offset to read from next. It doesn't wait for more output, sends no heartbeat and doesn't touch the Run's heartbeat file, so reading never counts as the Sender being there: a Run nobody waits for still stops at the unattended limit, and a finished Run's folder still goes when that limit passes after the last real attach. Attaching does count, so the dashboard can't use it. A dashboard page left open would otherwise keep an abandoned Run alive for as long as it stays open.

The output is the stored output, so its paths are already the Sender's ([ADR 0011](0011-a-mirror-sits-at-the-checkouts-own-path.md)) and its Project Secrets are already hidden ([ADR 0044](0044-project-secrets-ride-in-the-start-request-and-are-hidden-by-exact-value.md)).

`run.ReadOutput` asks every Machine in the Pool, as `ibx stop` does, because the Sender keeps no record of where a Run still is, and prefers a Machine where the Run still goes over one that holds a finished copy, which a lost Repeatable Run leaves behind. `ibx output RUN` prints all of it, standard output and standard error to their own streams. The dashboard's page for a Run reads it again every 2 seconds through `/api/run` on the live stream, and asks only for the last 256 KiB. The page keeps the end of the output in view while it grows, until the person scrolls up. The helper finds where that starts from the frame headers alone and begins at the next line, so a test suite with megabytes of output doesn't travel over SSH every 2 seconds.

Once the helper has deleted a finished Run's folder, its output is gone. The Run's page then shows the Run's log entry, which holds everything but the output. The page also shows the last 30 Runs with the same Title in the same Project ([ADR 0061](0061-the-dashboard-names-commands-by-their-title-and-shows-figures-before-prose.md)), so a person sees whether this one was slow or failed out of the ordinary.

## Searching the log

The Runs page picks a day with the browser's date field, and the address and `ibx log` also take a time or a duration such as `2h`.

`runlog.Filter` matches part of the command, the Machine, the Checkout, an exit code or any failure, and the time the Run started. Failure means an exit code other than 0, or an ibx error such as a lost Machine. `ibx log` takes them as flags, and the dashboard's Runs page, `/api/runs` and `/api/log` as query parameters with the same names, so a search moves between them unchanged and the page's address holds the search. The page asks for the Runs that went to a Machine unless `kind` in its address says otherwise, since commands kept on the Sender outnumber them and have no result. They all parse times with `runlog.ParseWhen`. The dashboard offers the Machines and Checkouts that appear in the log as choices, because a person comparing past Runs wants the ones that ran, and a Machine that has left the Pool still has Runs in the log. `/api/runs` gives the Runs page what `/api/log` finds, newest first, with those choices and, in `matched`, the count, failures, median and total time of every match, however few it lists. A search it can't read is part of its answer rather than an error, so the page keeps its choices and says what was wrong.

## Considered options

- **Read with `attach` and close the session after the output so far.** Rejected because each attach touches the heartbeat file and would keep a Run alive while a page shows it.
- **Copy the output to the Sender when the Run ends, and read it there.** Rejected because it doubles the disk space for every Run to serve the few a person opens; the log keeps what comparing Runs needs.
- **A search box that matches the whole log entry.** Rejected because a Machine's name or a Checkout's path also appears in commands, so separate fields find what was asked for.
