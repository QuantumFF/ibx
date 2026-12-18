# The helper reserves room when the Sender chooses it

The Chooser ([ADR 0035](0035-the-chooser-ranks-machines-by-free-cores.md)) works from reports that every Sender reads at about the same moment when agents start Runs together. Each sees the same idle Machine and picks it. The push that follows takes from a fraction of a second to minutes, and until the Run starts nothing on the Machine shows it. So the Sender reserves room on the chosen Machine before it pushes, and the helper counts the reservation as an unfinished Run at once, in its report and against its Run limit.

## Reserving

The reservation request names the Run and the number of unfinished Runs the Sender counted when it chose. Under `start.lock`, the same lock that guards starting a Run ([ADR 0034](0034-machine-settings-change-through-the-helper.md)), the helper refuses when:

- the Machine is Paused, or full;
- it now has more unfinished Runs and reservations than the Sender counted.

The second refusal is what makes Runs started together spread out. The first Sender to reserve wins. The others learn that the Machine is busier than they thought. The helper answers every reservation with its report as it stands after the request, so a refused Sender has the new count without asking again.

On a refusal the Sender gives the Chooser the new report and chooses again. When the Machine refused because it is Paused, full, or for a reason the report doesn't show, the Chooser leaves it out with the helper's reason. When it refused only because its count went up, it stays in the choice with the new count. Leaving it out there too would fail a Run whenever several Senders raced for two Machines, though either still had room. Every refusal of the second kind means another Run got room, so the choosing ends. The Sender still stops after 10 choices.

A Rejoin reserves nothing, since its Run is already counted.

## Releasing

Starting the Run removes its reservation under the same lock, so the Run never counts twice. Starting doesn't count the Run's own reservation against the Run limit. A Setup Script the Run needs starts under an ID of its own while the Run still holds its reservation, so its start request names the Run, and the helper doesn't count that Run's reservation against the limit either; otherwise a Machine with a limit of 1 would refuse every Run that needs a Setup Script. For the same reason, while a Setup Script runs, the helper counts it and the reservation of the Run it names as one, in its report and against the limit for every other start; otherwise two reserved Runs that each need a Setup Script would fill a limit of 2 as soon as the first script started, and the second would be refused.

When the Sender fails before it asks for the start, it releases the reservation. When it can't, because it was killed or lost the Machine, the reservation lapses 30 seconds after the last renewal. The Sender renews it every 10 seconds while it pushes, so a long first copy keeps its room. A lapsed reservation is a file the helper deletes when it next counts.

Each reservation is a file in `reservations/` in the Machine's state folder, named for the Run, and its modification time is the last renewal. A file makes reservations from every Sender visible to each other without a process on the Machine.

## Considered options

- **Reserving in the report request.** Rejected because every Machine asked would hold room for a Run that goes to one of them.
- **A reservation held by an open SSH session.** It needs no expiry, but the session stays open through the push, and a helper that misses the end of a dropped session keeps the room until sshd notices.
- **Starting the Run before the push and having it wait for the files.** Rejected because the Run's folder, command and Rejoin record ([ADR 0027](0027-rejoin-finds-the-run-through-a-record-on-the-sender.md)) depend on the files sent.
