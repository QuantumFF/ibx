import type { Queued } from "./api.gen"
import { when } from "./format"
import { LiveState, useLive } from "./live"

type MachineQueue = { machine: string; runs: Queued[] }

function byMachine(queued: Queued[]) {
  const machines: MachineQueue[] = []
  for (const q of queued) {
    const last = machines.at(-1)
    if (last?.machine === q.machine) {
      last.runs.push(q)
    } else {
      machines.push({ machine: q.machine, runs: [q] })
    }
  }
  return machines
}

export function Queue() {
  const live = useLive<Queued[]>("/api/queue")
  return (
    <div className="grid gap-5">
      <LiveState connection={live.connection} />
      <p>
        Each Machine takes the Runs waiting for it in this order. Moving a Run moves it to that
        number in every Queue it waits in, as <code>ibx queue move RUN POSITION</code> does in a
        terminal.
      </p>
      {live.problem && <p role="alert">Not every Machine answered: {live.problem}</p>}
      {live.data?.length === 0 && <p>No Runs are waiting.</p>}
      {byMachine(live.data ?? []).map(({ machine, runs }) => (
        <section
          key={machine}
          aria-labelledby={`queue-${machine}`}
          data-queue={machine}
          className="rounded-xl border bg-card p-4 lg:p-6"
        >
          <h2 id={`queue-${machine}`} className="mb-4 text-lg font-semibold">
            {machine}
          </h2>
          <ol className="grid gap-3">
            {runs.map((q) => (
              <li
                key={q.run}
                data-queued={q.run}
                className="grid gap-1 rounded-lg border px-4 py-3 [overflow-wrap:anywhere]"
              >
                <p>
                  <strong data-position>Number {q.position}</strong>{" "}
                  <code data-command className="font-mono">
                    {q.command}
                  </code>
                </p>
                <p className="text-sm text-muted-foreground">
                  Run {q.run}
                  {q.from && ` from ${q.from}`}, waiting since {when(q.since)}
                </p>
                <p data-reason>Why it waits: {q.reason}</p>
              </li>
            ))}
          </ol>
        </section>
      ))}
    </div>
  )
}
