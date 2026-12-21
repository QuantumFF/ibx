import { Link } from "@tanstack/react-router"
import type { LoggedRun, Phase } from "./api.gen"
import { when } from "./format"

export function span(ms: number) {
  const s = ms / 1000
  if (s <= 0) {
    return "0 s"
  }
  if (s < 10) {
    return `${s.toFixed(1)} s`
  }
  if (s < 60) {
    return `${Math.round(s)} s`
  }
  if (s < 3600) {
    const whole = Math.round(s)
    return `${Math.floor(whole / 60)} min ${whole % 60} s`
  }
  if (s < 48 * 3600) {
    const minutes = Math.round(s / 60)
    return `${Math.floor(minutes / 60)} h ${minutes % 60} min`
  }
  return `${Math.floor(s / 86400)} days`
}

export function size(bytes: number) {
  if (bytes < 2 ** 30) {
    return `${Math.floor(bytes / 2 ** 20)} MiB`
  }
  return `${(bytes / 2 ** 30).toFixed(1)} GiB`
}

export function exitText(exit?: number) {
  return exit === undefined ? "no exit code" : `exit code ${exit}`
}

const phaseColour: Record<string, string> = {
  connect: "bg-[oklch(0.72_0.16_293)]",
  push: "bg-[oklch(0.76_0.14_230)]",
  setup: "bg-[oklch(0.83_0.16_84)]",
  queue: "bg-[oklch(0.6_0_0)]",
  command: "bg-[oklch(0.66_0.19_257)]",
  return: "bg-[oklch(0.73_0.17_350)]",
}

const outcomeColour: Record<string, string> = {
  ok: "bg-ok",
  failed: "bg-destructive",
  broke: "bg-warn",
}

const outcomeText: Record<string, string> = {
  ok: "text-ok",
  failed: "text-destructive",
  broke: "text-warn",
}

export function OutcomeDot({ outcome }: { outcome: string }) {
  return (
    <span
      aria-hidden="true"
      className={`mt-2 size-2 shrink-0 rounded-full ${outcomeColour[outcome] ?? "bg-muted-foreground"}`}
    />
  )
}

export function Timing({ phases, wide }: { phases: Phase[]; wide?: boolean }) {
  if (phases.length === 0) {
    return null
  }
  return (
    <span
      aria-hidden="true"
      className={`flex h-2 overflow-hidden rounded-full bg-secondary ${wide ? "w-full" : "w-28"}`}
    >
      {phases.map((p) => (
        <span key={p.tone} className={phaseColour[p.tone]} style={{ flexGrow: p.millis }} />
      ))}
    </span>
  )
}

export function PhaseNumbers({ phases }: { phases: Phase[] }) {
  return (
    <dl className="grid grid-cols-2 gap-x-6 gap-y-2 sm:grid-cols-3">
      {phases.map((p) => (
        <div key={p.tone} className="flex items-center gap-2">
          <span
            aria-hidden="true"
            className={`size-2.5 shrink-0 rounded-sm ${phaseColour[p.tone]}`}
          />
          <dt className="text-muted-foreground">{p.name}</dt>
          <dd className="ml-auto font-mono tabular-nums">{span(p.millis)}</dd>
        </div>
      ))}
    </dl>
  )
}

function Chip({ children, warn }: { children: React.ReactNode; warn?: boolean }) {
  return (
    <li
      className={`rounded-full border px-2.5 py-0.5 text-xs ${warn ? "border-warn/40 text-warn" : "text-muted-foreground"}`}
    >
      {children}
    </li>
  )
}

export function Chips({ run }: { run: LoggedRun }) {
  const chips = [
    run.project && <Chip key="project">{run.project}</Chip>,
    run.agent && <Chip key="agent">{run.agent}</Chip>,
    run.sender && <Chip key="sender">from {run.sender}</Chip>,
    run.memory > 0 && <Chip key="memory">peak {size(run.memory)}</Chip>,
    run.rejoined && <Chip key="rejoined">Rejoined</Chip>,
    run.lost && (
      <Chip key="lost" warn>
        Lost
      </Chip>
    ),
    run.moved && <Chip key="moved">Moved</Chip>,
    run.repeats && <Chip key="repeats">Repeats {run.repeats}</Chip>,
  ].filter(Boolean)
  if (chips.length === 0) {
    return null
  }
  return <ul className="flex flex-wrap gap-1.5">{chips}</ul>
}

export function Summary({ run }: { run: LoggedRun }) {
  return (
    <p className="text-sm text-muted-foreground">
      {when(run.start)} {run.kind === "local" ? "here" : `on ${run.machine}`}, took{" "}
      {span(run.millis)},{" "}
      <span className={outcomeText[run.outcome] ?? ""}>{exitText(run.exit)}</span>
    </p>
  )
}

export function LoggedRow({ run }: { run: LoggedRun }) {
  const command = (
    <code data-command className="font-mono">
      {run.command}
    </code>
  )
  return (
    <li
      data-logged={run.run}
      className="flex gap-3 border-t px-1 py-3 first:border-t-0 [overflow-wrap:anywhere]"
    >
      <OutcomeDot outcome={run.outcome} />
      <div className="grid min-w-0 flex-1 gap-1">
        <p>
          {run.run ? (
            <Link
              id={`logged-${run.run}-${Date.parse(run.start)}`}
              to="/run"
              search={{ id: run.run }}
              className="underline-offset-4 hover:underline"
            >
              {command}
            </Link>
          ) : (
            command
          )}
        </p>
        <Summary run={run} />
        <Chips run={run} />
        {run.checkout && <p className="text-sm text-muted-foreground">in {run.checkout}</p>}
        {run.reason && <p data-reason>Why there: {run.reason}</p>}
        {run.error && <p className="text-warn">ibx: {run.error}</p>}
      </div>
      <div className="hidden shrink-0 flex-col items-end gap-2 sm:flex">
        <p className="font-mono text-sm tabular-nums">{span(run.millis)}</p>
        <Timing phases={run.phases} />
      </div>
    </li>
  )
}

export const phaseLegend = [
  { tone: "connect", name: "Connecting" },
  { tone: "push", name: "Sending files" },
  { tone: "setup", name: "Setup Scripts" },
  { tone: "queue", name: "Waiting in the Queue" },
  { tone: "command", name: "The command" },
  { tone: "return", name: "Bringing files back" },
]

export function PhaseLegend() {
  return (
    <ul aria-label="Phases of a Run" className="flex flex-wrap gap-x-4 gap-y-1 text-sm">
      {phaseLegend.map((p) => (
        <li key={p.tone} className="flex items-center gap-1.5 text-muted-foreground">
          <span aria-hidden="true" className={`size-2.5 rounded-sm ${phaseColour[p.tone]}`} />
          {p.name}
        </li>
      ))}
    </ul>
  )
}
