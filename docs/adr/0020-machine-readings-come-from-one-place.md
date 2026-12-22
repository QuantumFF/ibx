# A Machine's readings come from one place, and a test build can replace them

The helper reads the time, free disk space, memory, CPU times, the load average, power and running programs through one interface, `readings.Source` in `internal/readings`. Every rule that depends on them, such as "unused for 14 days" or "idle for 10 minutes", asks that interface and nothing else. Nothing that a rule decides on calls `time.Now` or reads `/proc` directly.

The real readings come from `/proc`, `/sys` and `statfs`, with no library. A library such as gopsutil brings Windows and macOS dependencies into the helper for no gain, since ibx only runs on Linux ([ADR 0009](0009-the-sender-talks-to-the-helper-in-frames.md)).

## What each reading holds

- CPU is the time all cores spent busy and in total since boot, not a percentage. A percentage needs two samples and a window, and the rule that wants one, idle for 10 minutes, owns that window. A test can supply growing totals together with a growing clock.
- The load average is the first number in `/proc/loadavg`, the 1-minute average. The Chooser reads it once per request ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)).
- A Machine with no battery counts as plugged in. With a battery, the mains entry's `online` decides, and without a mains entry the battery's `status`, since some laptops name the mains entry `AC` or `ACAD` and some have none.
- Programs are each process's ID, parent, name, CPU time, memory and start, all from `/proc/<pid>/stat`.
- A program's detail is its arguments, its folder and the environment variables the caller names, and no others, because an environment holds secrets. Linux lets only the same user read it, so another person's programs have none.

## Test builds

A build with the Go build tag `ibxtestreadings` reads `test-readings.json` in the Machine's state folder before each reading, and any value the file gives replaces the real one. A value it leaves out stays real. Tests write the file on a container Machine over `docker exec`, so a rule that waits 14 days takes milliseconds, and they can change it between Runs. `harness.BuildTestIBX` makes such a build.

A build without the tag has no code that reads the file, so a person can't change ibx's view of a Machine by accident, and a test checks that.

## Considered options

- **An environment variable that turns the override on.** Rejected because environment variables don't reach the helper over SSH, and a release build would carry the override code.
- **A clock passed in from the Sender.** Rejected because the rules run on the Machine, and the Sender's clock may differ from the Machine's.
