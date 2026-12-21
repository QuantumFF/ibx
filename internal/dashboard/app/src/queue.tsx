import { Button } from "@ui-sdk/react/button"
import { useAct } from "./act"
import type { Move, Queued } from "./api.gen"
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

const move =
  "inline-flex h-8 items-center rounded-md border bg-input/30 px-3 text-sm font-medium outline-none hover:bg-input/50 focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-disabled:opacity-50 aria-disabled:hover:bg-input/30"

type MoveProps = {
  q: Queued
  label: string
  name: string
  to: number
  stuck: string
}

function MoveButton({ q, label, name, to, stuck }: MoveProps) {
  const act = useAct()
  const request: Move = { run: q.run, position: to }
  return (
    <Button
      id={`move-${name}-${q.machine}-${q.run}`}
      className={move}
      disabled={stuck !== ""}
      focusableWhenDisabled
      onClick={() => act("/api/queue/move", request)}
    >
      {label}
      <span className="sr-only">
        : {q.command}
        {stuck || `, now number ${q.position} for ${q.machine}`}
      </span>
    </Button>
  )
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
            {runs.map((q, i) => (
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
                <p className="mt-2 flex flex-wrap gap-2">
                  <MoveButton
                    q={q}
                    label="Move to first"
                    name="first"
                    to={1}
                    stuck={i === 0 ? ` is already first for ${q.machine}` : ""}
                  />
                  <MoveButton
                    q={q}
                    label="Move up"
                    name="up"
                    to={q.position - 1}
                    stuck={i === 0 ? ` is already first for ${q.machine}` : ""}
                  />
                  <MoveButton
                    q={q}
                    label="Move down"
                    name="down"
                    to={q.position + 1}
                    stuck={i === runs.length - 1 ? ` is already last for ${q.machine}` : ""}
                  />
                </p>
              </li>
            ))}
          </ol>
        </section>
      ))}
    </div>
  )
}
