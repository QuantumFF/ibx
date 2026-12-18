# Sync speed

What a Run costs beyond its command, measured against a container Machine. The spec's targets come from the Bash version on a home network: a sync with almost no changes took 110 to 240 ms, and the whole overhead of a command was about 0.26 s.

## Running the benchmark

```sh
go test -count=3 -run '^$' -bench Overhead -benchtime 30x ./cmd/ibx
```

`BenchmarkOverhead` in `cmd/ibx/overhead_test.go` builds ibx, starts one container Machine as [ADR 0007](adr/0007-test-machines-are-containers.md) describes, and makes a Checkout with 3,000 files in 20 commits and a `node_modules` folder of 20,000 files on the Sender and on the Machine. It then times `ibx run true`, with no changes and with one file changed before each Run. The numbers for each step come from the `timing` field of each Run's log entry, described in [ADR 0017](adr/0017-the-sender-logs-each-run-as-a-json-line.md). The sync is the push plus the return of changed files; the total is the wall time of `ibx run true`, so it includes the command's own session.

The container is on the same computer, so the numbers carry no network delay. A home network adds a few milliseconds for each round trip, and a Run makes four or five of them.

## Results

Measured on 2026-12-18: AMD Ryzen 5 7600X, Linux 7.3.9 (CachyOS), Docker 29.10.2, OpenSSH 10.6p2, rsync 3.5.2 on the Sender and Alpine 3.22's rsync on the Machine. Milliseconds per Run, mean of 30 Runs, three rounds within 2% of each other.

A new SSH connection to the container took 112 ms, almost all of it the handshake.

| Change | Step | Before | After |
|---|---|---:|---:|
| none | connect | 117 | 9 |
| | push | 418 | 36 |
| | return | 216 | 27 |
| | sync | 634 | 63 |
| | command (`true`) | 142 | 33 |
| | total | 895 | 108 |
| one file | push | 586 | 87 |
| | return | 202 | 48 |
| | sync | 788 | 135 |
| | total | 1052 | 180 |

"Before" is commit b614513. Where its time went:

- Every session and copy opened its own SSH connection, five or six for each Run.
- The push copied the whole git folder with rsync, which took 75 ms with a warm connection. It then sent every unchanged file through a second rsync, which took 115 ms, to restore any file missing from the Mirror.
- The scan after the Run walked the 20,000 files of `node_modules` on the Machine, which took 70 ms.

Now Runs share one connection to each Machine, as [ADR 0022](adr/0022-runs-share-one-ssh-connection-per-machine.md) records. The push asks the Machine which files are missing and copies the git folder only when it differs, and the scan skips dependency folders, as [ADR 0019](adr/0019-files-come-back-by-comparing-with-the-last-sync.md) records.

With a warm connection, the remaining steps of an unchanged push cost about 10 ms to list and hash the Checkout, 12 ms to fingerprint the git folder on the Sender, and 15 ms for the probe on the Machine. A changed file adds one rsync of about 50 ms, most of it spent starting `rsync` and the helper on both sides.
