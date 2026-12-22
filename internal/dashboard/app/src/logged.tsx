import { Link } from "@tanstack/react-router"
import { Bot, FolderGit2, MemoryStick, Monitor } from "lucide-react"
import type { ReactNode } from "react"
import type { LoggedRun, Segment } from "./api.gen"
import { exit, size, span, when } from "./format"

export const phaseFill: Record<string, string> = {
  connect: "fill-phase-connect bg-phase-connect",
  push: "fill-phase-push bg-phase-push",
  setup: "fill-phase-setup bg-phase-setup",
  queue: "fill-phase-queue bg-phase-queue",
  command: "fill-phase-command bg-phase-command",
  return: "fill-phase-return bg-phase-return",
}

export const phases = [
  { tone: "connect", name: "Connecting" },
  { tone: "push", name: "Sending files" },
  { tone: "setup", name: "Setup Scripts" },
  { tone: "queue", name: "Waiting in the Queue" },
  { tone: "command", name: "The command" },
  { tone: "return", name: "Bringing files back" },
]

export const outcomeDot: Record<string, string> = {
  ok: "bg-ok",
  failed: "bg-destructive",
  broke: "bg-warn",
}

export const outcomeText: Record<string, string> = {
  ok: "",
  failed: "text-destructive",
  broke: "text-warn",
}

export function PhaseLegend() {
  return (
    <ul aria-label="Phases of a Run" className="flex flex-wrap gap-x-4 gap-y-1 text-sm">
      {phases.map((p) => (
        <li key={p.tone} className="flex items-center gap-1.5 text-muted-foreground">
          <span aria-hidden="true" className={`size-2.5 rounded-[2px] ${phaseFill[p.tone]}`} />
          {p.name}
        </li>
      ))}
    </ul>
  )
}

export function Timing({ segments, wide = false }: { segments: Segment[]; wide?: boolean }) {
  if (segments.length === 0) {
    return null
  }
  return (
    <svg
      viewBox="0 0 100 1"
      preserveAspectRatio="none"
      role="img"
      aria-label={`Where the time went: ${segments.map((s) => `${s.name} ${span(s.took_ms)}`).join(", ")}`}
      className={`h-2 w-full overflow-hidden rounded-full ${wide ? "" : "sm:w-40"}`}
    >
      {segments.map((s) => (
        <rect key={s.tone} className={phaseFill[s.tone]} x={s.at} width={s.width} height={1} />
      ))}
    </svg>
  )
}

function Chip({ children, warn = false }: { children: ReactNode; warn?: boolean }) {
  return (
    <span
      data-warn={warn}
      className="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs text-muted-foreground data-[warn=true]:border-warn/40 data-[warn=true]:text-warn [&>svg]:size-3"
    >
      {children}
    </span>
  )
}

export function Chips({ run }: { run: LoggedRun }) {
  return (
    <p className="flex flex-wrap gap-1.5">
      {run.project && (
        <Chip>
          <FolderGit2 aria-hidden="true" />
          {run.project}
        </Chip>
      )}
      {run.agent && (
        <Chip>
          <Bot aria-hidden="true" />
          {run.agent}
        </Chip>
      )}
      {run.sender && (
        <Chip>
          <Monitor aria-hidden="true" />
          from {run.sender}
        </Chip>
      )}
      {run.peak_memory > 0 && (
        <Chip>
          <MemoryStick aria-hidden="true" />
          peak {size(run.peak_memory)}
        </Chip>
      )}
      {run.rejoined && <Chip>Rejoined</Chip>}
      {run.lost && <Chip warn>Lost</Chip>}
      {run.moved && <Chip>Moved</Chip>}
      {run.repeats && <Chip>Repeats {run.repeats}</Chip>}
    </p>
  )
}

export function OutcomeDot({ outcome }: { outcome: string }) {
  return (
    <span
      aria-hidden="true"
      className={`size-2 shrink-0 rounded-full ${outcomeDot[outcome] ?? "bg-muted-foreground"}`}
    />
  )
}

export function PhaseNumbers({ segments }: { segments: Segment[] }) {
  return (
    <dl className="grid grid-cols-2 gap-x-6 gap-y-2 sm:grid-cols-3">
      {segments.map((s) => (
        <div key={s.tone} className="flex items-center gap-2">
          <span
            aria-hidden="true"
            className={`size-2.5 shrink-0 rounded-[2px] ${phaseFill[s.tone]}`}
          />
          <dt className="text-muted-foreground">{s.name}</dt>
          <dd className="ml-auto font-mono tabular-nums">{span(s.took_ms)}</dd>
        </div>
      ))}
    </dl>
  )
}

export function Summary({ run }: { run: LoggedRun }) {
  return (
    <p className="text-sm text-muted-foreground">
      {when(run.start)} {run.kind === "local" ? "here" : `on ${run.machine}`}, took{" "}
      {span(run.took_ms)}, <span className={outcomeText[run.outcome]}>{exit(run.exit_code)}</span>
    </p>
  )
}

export function loggedID(run: LoggedRun) {
  return `logged-${run.run}-${Date.parse(run.start)}`
}

export function LoggedRunRow({ run }: { run: LoggedRun }) {
  const command = (
    <code data-command className="font-mono text-sm [overflow-wrap:anywhere]">
      {run.command}
    </code>
  )
  return (
    <li
      data-logged={run.run}
      className="grid gap-3 border-b py-3 last:border-0 sm:grid-cols-[auto_minmax(0,1fr)_auto]"
    >
      <span className="mt-1.5 hidden sm:block">
        <OutcomeDot outcome={run.outcome} />
      </span>
      <div className="grid min-w-0 gap-1.5">
        <p>
          {run.run ? (
            <Link id={loggedID(run)} to="/run" search={{ id: run.run }} className="hover:underline">
              {command}
            </Link>
          ) : (
            command
          )}
        </p>
        <Summary run={run} />
        <Chips run={run} />
        {run.checkout && (
          <p className="text-sm text-muted-foreground [overflow-wrap:anywhere]">
            in {run.checkout}
          </p>
        )}
        {run.reason && (
          <p data-reason className="text-sm">
            Why there: {run.reason}
          </p>
        )}
        {run.error && <p className="text-sm text-destructive">ibx: {run.error}</p>}
      </div>
      <div className="grid content-start gap-2 sm:justify-items-end">
        <p className="font-mono text-sm tabular-nums">{span(run.took_ms)}</p>
        <Timing segments={run.segments} />
      </div>
    </li>
  )
}
