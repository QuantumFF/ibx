import { Link } from "@tanstack/react-router"
import { ChevronRight } from "lucide-react"
import type { CurrentRun, LocalCommand, Machine, Queued, Readings } from "./api.gen"
import { cn } from "./cn"
import { count, known, projectName, shortPath, size, span } from "./format"
import { InfoTip } from "./info"
import { named } from "./known-settings"
import { OutcomeIcon } from "./logged"
import { Gauges } from "./meter"
import { useNow } from "./now"
import { Badge, Prose, Words } from "./ui"

export function Elapsed({ since }: { since: string }) {
  const now = useNow(1000)
  return <>{span(Math.floor(Math.max(0, now - Date.parse(since)) / 1000) * 1000)}</>
}

export function Conditions({ r, sender = false }: { r?: Readings; sender?: boolean }) {
  const said = [
    sender && "this computer",
    r?.in_use && "in use",
    r?.battery && !r.plugged && "on battery",
    ...(r?.running ?? []).map((program) => `${program} running`),
  ].filter((each) => typeof each === "string")
  if (said.length === 0) {
    return null
  }
  const text = said.join(", ")
  return (
    <p className="text-xs text-muted-foreground">{text.charAt(0).toUpperCase() + text.slice(1)}</p>
  )
}

export function stateOf(m: Machine) {
  const said = m.state.startsWith(`${m.name} `) ? m.state.slice(m.name.length + 1) : m.state
  return said.charAt(0).toUpperCase() + said.slice(1)
}

export function heldBack(m: Machine) {
  switch (m.badge.label) {
    case "Taking Runs":
    case "Paused":
      return ""
    case "Full":
      return m.report?.run_limit
        ? `Limit of ${count(m.report.run_limit, "Run", "Runs")} reached`
        : "Every core has a Run"
  }
  return named(stateOf(m))
}

export function StateBadge({ m }: { m: Machine }) {
  return (
    <span data-state title={m.state} className="inline-flex">
      <Badge tone={m.badge.tone}>{m.badge.label}</Badge>
    </span>
  )
}

export const place =
  "grid size-6 place-items-center rounded-full border text-xs text-muted-foreground tabular-nums"

const work =
  "relative grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-3 rounded-lg px-2 py-2"
const wholeRow =
  "rounded-sm outline-none after:absolute after:inset-0 after:rounded-lg focus-visible:after:ring-[3px] focus-visible:after:ring-ring focus-visible:after:ring-inset"

function Going({ c }: { c: CurrentRun }) {
  const about = c.setup_for
    ? `Setup Script for ${projectName(c.setup_for)}`
    : [c.checkout && shortPath(c.checkout), c.from && `from ${c.from}`].filter(Boolean).join(" · ")
  return (
    <li data-run={c.run} className={cn(work, "focus-within:bg-accent/50 hover:bg-accent/50")}>
      <OutcomeIcon look="going" />
      <div className="grid min-w-0 grid-cols-1 gap-0.5">
        <Link
          id={`current-${c.run}`}
          to="/run"
          search={{ id: c.run }}
          title={c.title}
          className={wholeRow}
        >
          <code
            data-command
            className="line-clamp-2 font-mono text-[0.8125rem] leading-snug font-medium sm:block sm:truncate"
          >
            <Words text={c.title} />
          </code>
        </Link>
        <p
          data-reason
          title={c.reason}
          className="flex min-w-0 items-center text-xs text-muted-foreground"
        >
          <span className="truncate">{about}</span>
          {known(c.started) && (
            <span className="shrink-0 whitespace-pre tabular-nums sm:hidden">
              {about && " · "}
              <Elapsed since={c.started ?? ""} />
            </span>
          )}
          {c.reason && !c.setup_for && (
            <span className="relative z-10">
              <InfoTip id={`why-${c.run}`} name="why this Machine">
                {named(c.reason)}
              </InfoTip>
            </span>
          )}
        </p>
      </div>
      <span className="flex items-center gap-1 text-sm tabular-nums [&>svg]:size-4 [&>svg]:text-muted-foreground">
        {known(c.started) && (
          <span className="max-sm:hidden">
            <Elapsed since={c.started ?? ""} />
          </span>
        )}
        <ChevronRight aria-hidden="true" />
      </span>
    </li>
  )
}

function InQueue({ q }: { q: Queued }) {
  return (
    <li data-queued={q.run} className={work}>
      <span aria-hidden="true" className={place}>
        {q.position}
      </span>
      <div className="min-w-0">
        <span className="sr-only">Number {q.position} in the Queue: </span>
        <code className="block truncate font-mono text-[0.8125rem] font-medium" title={q.title}>
          {q.title}
        </code>
      </div>
      <span className="pr-5 text-sm whitespace-nowrap text-muted-foreground tabular-nums">
        waiting <Elapsed since={q.since} />
      </span>
    </li>
  )
}

function Local({ c }: { c: LocalCommand }) {
  return (
    <li data-local={c.pid} className={work}>
      <OutcomeIcon look="local" />
      <div className="grid min-w-0 grid-cols-1 gap-0.5">
        <code
          data-command
          title={c.title}
          className="block truncate font-mono text-[0.8125rem] leading-snug font-medium"
        >
          {c.title}
        </code>
        <p className="flex min-w-0 text-xs text-muted-foreground [&>span+span]:before:whitespace-pre [&>span+span]:before:content-['_·_']">
          <span data-session title={c.session} className="truncate sm:shrink-0">
            {c.session_name}
          </span>
          {c.dir && (
            <span data-dir title={c.dir} className="min-w-0 truncate max-sm:hidden">
              {shortPath(c.dir)}
            </span>
          )}
          {known(c.started) && (
            <span className="shrink-0 tabular-nums">
              <Elapsed since={c.started ?? ""} />
            </span>
          )}
        </p>
        {c.reason && (
          <p data-reason className="text-xs [overflow-wrap:anywhere] text-muted-foreground">
            <span className="sr-only">Why here: </span>
            <Prose text={c.reason} />
          </p>
        )}
      </div>
      <p className="grid text-right sm:pr-5 text-sm whitespace-nowrap tabular-nums">
        <span>{c.cores.toFixed(1)} cores</span>
        <span className="text-xs text-muted-foreground">{size(c.memory)}</span>
      </p>
    </li>
  )
}

export function MachineRow({ m, queue }: { m: Machine; queue: Queued[] }) {
  const r = m.report
  const held = heldBack(m)
  return (
    <li data-machine={m.name} className="py-4 first:pt-0 last:pb-0">
      <div className="grid gap-x-8 gap-y-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.6fr)] lg:items-start">
        <div className="grid min-w-0 grid-cols-1 content-start gap-1">
          <div className="flex min-w-0 items-baseline gap-3">
            <h3 className="min-w-0 text-[0.9375rem] font-semibold">
              <Link
                id={`machine-${m.name}`}
                to="/machines"
                search={{ machine: m.name }}
                className="block truncate rounded-sm outline-none hover:underline focus-visible:ring-[3px] focus-visible:ring-ring"
              >
                {m.name}
              </Link>
            </h3>
            <StateBadge m={m} />
          </div>
          {held && (
            <p className="text-xs [overflow-wrap:anywhere] text-muted-foreground lg:line-clamp-2">
              {held}
            </p>
          )}
          <Conditions r={r} sender={m.sender} />
        </div>
        {r && (
          <div className="grid grid-cols-3 gap-x-4 lg:gap-x-6">
            <Gauges r={r} short />
          </div>
        )}
      </div>
      {(m.current.length > 0 || queue.length > 0) && (
        <ul
          aria-label={`${count(m.current.length, "Run", "Runs")} going on ${m.name}, ${queue.length} waiting`}
          className="mt-3 -mx-2 grid"
        >
          {m.current.map((c) => (
            <Going key={c.run} c={c} />
          ))}
          {queue.map((q) => (
            <InQueue key={q.run} q={q} />
          ))}
        </ul>
      )}
      {m.local.length > 0 && (
        <>
          <h4 id={`local-${m.name}`} className="mt-3 text-xs text-muted-foreground">
            Outside ibx
          </h4>
          <ul aria-labelledby={`local-${m.name}`} className="-mx-2 grid">
            {m.local.map((c) => (
              <Local key={c.pid} c={c} />
            ))}
          </ul>
        </>
      )}
    </li>
  )
}
