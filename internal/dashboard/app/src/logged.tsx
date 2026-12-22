import { Link } from "@tanstack/react-router"
import { Check, CircleDashed, type LucideIcon, Undo2, X, Zap } from "lucide-react"
import type { LoggedRun } from "./api.gen"
import { cn } from "./cn"
import { ago, clock, ended, projectName, shortPath, size, span, when } from "./format"
import { Prose, Words } from "./ui"

type Look = { icon: LucideIcon; tone: string; text: string }

const looks: Record<string, Look> = {
  ok: { icon: Check, tone: "text-muted-foreground", text: "text-muted-foreground" },
  failed: {
    icon: X,
    tone: "bg-destructive/15 text-destructive",
    text: "text-destructive",
  },
  broke: { icon: Zap, tone: "bg-warn/15 text-warn", text: "text-warn" },
  local: { icon: Undo2, tone: "text-muted-foreground", text: "text-muted-foreground" },
  going: {
    icon: CircleDashed,
    tone: "text-brand [&>svg]:animate-spin [&>svg]:[animation-duration:3s] motion-reduce:[&>svg]:animate-none",
    text: "text-brand",
  },
}

export function lookOf(run: LoggedRun) {
  return run.kind === "local" ? "local" : run.outcome
}

export function OutcomeIcon({ look, large = false }: { look: string; large?: boolean }) {
  const { icon: Icon, tone } = looks[look] ?? (looks.failed as Look)
  return (
    <span
      aria-hidden="true"
      className={cn(
        "grid shrink-0 place-items-center rounded-full",
        large ? "size-9 [&>svg]:size-5" : "size-6 [&>svg]:size-4",
        tone,
      )}
    >
      <Icon />
    </span>
  )
}

export function result(run: LoggedRun) {
  if (run.kind === "local") {
    return "Kept here"
  }
  if (run.lost) {
    return "Lost"
  }
  if (run.error) {
    return "ibx error"
  }
  if (run.outcome === "ok") {
    return "Succeeded"
  }
  return run.exit_code === undefined ? "No exit code" : `Exit code ${run.exit_code}`
}

export function marksOf(run: LoggedRun) {
  return [run.rejoined && "rejoined", run.moved && "moved", run.repeats && "started again"].filter(
    (mark) => mark !== false && mark !== "",
  )
}

function shortly(run: LoggedRun) {
  return run.lost ? `${run.machine} stopped answering` : run.error
}

export function loggedID(run: LoggedRun) {
  return `logged-${run.run}-${Date.parse(run.start)}`
}

export function newestFirst(runs: LoggedRun[]) {
  return runs.toSorted((a, b) => Date.parse(b.start) - Date.parse(a.start))
}

export function longestOf(runs: LoggedRun[]) {
  return Math.max(1, ...runs.map((r) => r.took_ms))
}

const row =
  "grid grid-cols-[auto_minmax(0,1fr)] items-start gap-x-3 @3xl:grid-cols-[auto_minmax(0,1fr)_6.5rem_7.5rem_6.5rem_5.5rem] @3xl:items-center"

const keptRow =
  "grid grid-cols-[auto_minmax(0,1fr)] items-start gap-x-3 @3xl:grid-cols-[auto_minmax(0,1.4fr)_minmax(0,1fr)_5.5rem] @3xl:items-center"

export function KeptHead() {
  return (
    <div
      aria-hidden="true"
      className={cn(keptRow, "hidden border-b px-2 pb-2 text-xs text-muted-foreground @3xl:grid")}
    >
      <span className="w-6" />
      <span>Command</span>
      <span>Why it stayed here</span>
      <span className="text-right">Asked</span>
    </div>
  )
}

export function KeptRow({ run }: { run: LoggedRun }) {
  const about = [
    run.checkout ? shortPath(run.checkout) : projectName(run.project),
    run.agent,
  ].filter(Boolean)
  return (
    <li data-logged={run.run} className={cn(keptRow, "rounded-lg px-2 py-2.5")}>
      <OutcomeIcon look="local" />
      <div className="grid min-w-0 grid-cols-1 gap-0.5">
        <code
          data-command
          title={run.title}
          className="block truncate font-mono text-[0.8125rem] font-medium"
        >
          {run.title}
        </code>
        <p className="truncate text-xs text-muted-foreground" title={run.checkout}>
          {about.join(" · ")}
          <span className="@3xl:hidden"> · {clock(run.start)}</span>
        </p>
      </div>
      <p
        data-reason
        className="col-start-2 text-xs [overflow-wrap:anywhere] text-muted-foreground @3xl:col-start-3 @3xl:text-sm"
      >
        <Prose text={run.reason} />
      </p>
      <time
        dateTime={run.start}
        title={when(run.start)}
        className="hidden text-right text-sm text-muted-foreground tabular-nums @3xl:block"
      >
        {clock(run.start)}
      </time>
    </li>
  )
}

export function LoggedRunHead() {
  return (
    <div
      aria-hidden="true"
      className={cn(row, "hidden border-b px-2 pb-2 text-xs text-muted-foreground @3xl:grid")}
    >
      <span className="w-6" />
      <span>Command</span>
      <span>Machine</span>
      <span>Result</span>
      <span>Took</span>
      <span className="text-right">Started</span>
    </div>
  )
}

function Took({ run, longest }: { run: LoggedRun; longest: number }) {
  return (
    <div className="grid gap-1.5">
      <span className="tabular-nums">{span(run.took_ms)}</span>
      <span aria-hidden="true" className="block h-1 rounded-full bg-secondary">
        <span
          className="block h-full rounded-full bg-level"
          style={{ width: `${Math.max(2, (run.took_ms / longest) * 100)}%` }}
        />
      </span>
    </div>
  )
}

export function LoggedRunRow({
  run,
  now,
  longest,
  byClock = false,
}: {
  run: LoggedRun
  now: number
  longest: number
  byClock?: boolean
}) {
  const look = lookOf(run)
  const text = looks[look]?.text
  const started = byClock ? clock(run.start) : ago(run.start, now)
  const title = (
    <code
      data-command
      className="font-mono text-[0.8125rem] leading-snug font-medium line-clamp-2 @3xl:block @3xl:truncate"
    >
      <Words text={run.title} />
    </code>
  )
  const place = run.checkout ? shortPath(run.checkout) : projectName(run.project)
  const peak = run.peak_memory > 0 ? `${size(run.peak_memory)} peak` : ""
  return (
    <li
      data-logged={run.run}
      className={cn(
        row,
        "relative rounded-lg px-2 py-2.5",
        run.run && "focus-within:bg-accent/50 hover:bg-accent/50",
      )}
    >
      <OutcomeIcon look={look} />
      <div className="grid min-w-0 grid-cols-1 gap-0.5">
        {run.run ? (
          <Link
            id={loggedID(run)}
            to="/run"
            search={{ id: run.run }}
            title={run.title}
            className="rounded-sm outline-none after:absolute after:inset-0 after:rounded-lg focus-visible:after:ring-[3px] focus-visible:after:ring-ring focus-visible:after:ring-inset"
          >
            {title}
          </Link>
        ) : (
          title
        )}
        {look !== "local" && (
          <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs @3xl:hidden">
            <span className={text}>{result(run)}</span>
            <span>{run.machine}</span>
            <span className="tabular-nums">{span(run.took_ms)}</span>
            <span className="text-muted-foreground">{started}</span>
          </p>
        )}
        {look === "local" && (
          <p data-reason className="text-xs [overflow-wrap:anywhere] text-muted-foreground">
            <span className="sr-only">Why here: </span>
            <Prose text={run.reason} />
          </p>
        )}
        <p
          title={[run.error, run.checkout].filter(Boolean).join("\n")}
          className="flex min-w-0 text-xs text-muted-foreground [&>span+span]:before:whitespace-pre [&>span+span]:before:content-['_·_']"
        >
          <span className="min-w-0 truncate">
            {run.error && <span className="text-foreground">{ended(shortly(run))} </span>}
            {place}
          </span>
          {run.agent && <span className="shrink-0">{run.agent}</span>}
          {peak && <span className="hidden shrink-0 @md:inline">{peak}</span>}
          {marksOf(run).map((mark) => (
            <span key={String(mark)} className="shrink-0">
              {mark}
            </span>
          ))}
          {look === "local" && <span className="shrink-0 @3xl:hidden">{started}</span>}
        </p>
      </div>
      <div className="hidden text-sm @3xl:block">
        {look !== "local" && <span className="block truncate">{run.machine}</span>}
      </div>
      <div className={cn("hidden text-sm @3xl:block", text)}>{result(run)}</div>
      <div className="hidden text-sm @3xl:block">
        {look !== "local" && <Took run={run} longest={longest} />}
      </div>
      <time
        dateTime={run.start}
        title={when(run.start)}
        className="hidden text-right text-sm text-muted-foreground tabular-nums @3xl:block"
      >
        {started}
      </time>
    </li>
  )
}
