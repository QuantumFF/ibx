import { Link } from "@tanstack/react-router"
import {
  BatteryMedium,
  ChevronRight,
  Hourglass,
  type LucideIcon,
  MonitorPlay,
  UserRound,
} from "lucide-react"
import type { CurrentRun, Machine, Queued, Readings } from "./api.gen"
import { SparkBars } from "./charts"
import { cn } from "./cn"
import { count, known, projectName, shortPath, span } from "./format"
import { InfoTip } from "./info"
import { named } from "./known-settings"
import { OutcomeIcon } from "./logged"
import { Gauges } from "./meter"
import { useNow } from "./now"
import { useMachineColour } from "./pool-context"
import { Badge, MachineName } from "./ui"

export function Elapsed({ since }: { since: string }) {
  const now = useNow(1000)
  return <>{span(Math.floor(Math.max(0, now - Date.parse(since)) / 1000) * 1000)}</>
}

function Condition({ icon: Icon, children }: { icon: LucideIcon; children: string }) {
  return (
    <span className="inline-flex items-center gap-1 text-xs whitespace-nowrap text-muted-foreground [&>svg]:size-3">
      <Icon aria-hidden="true" />
      {children}
    </span>
  )
}

export function Conditions({ r }: { r: Readings }) {
  const onBattery = r.battery && !r.plugged
  if (!r.in_use && !onBattery && r.running.length === 0) {
    return null
  }
  return (
    <span className="flex flex-wrap gap-x-3 gap-y-1">
      {r.in_use && <Condition icon={UserRound}>In use</Condition>}
      {onBattery && <Condition icon={BatteryMedium}>On battery</Condition>}
      {r.running.map((program) => (
        <Condition key={program} icon={MonitorPlay}>{`${program} running`}</Condition>
      ))}
    </span>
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
      <Badge tone={m.badge.tone} dot>
        {m.badge.label}
      </Badge>
    </span>
  )
}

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
          <code data-command className="block truncate font-mono text-[0.8125rem] font-medium">
            {c.title}
          </code>
        </Link>
        <p
          data-reason
          title={c.reason}
          className="flex min-w-0 items-center text-xs text-muted-foreground"
        >
          <span className="truncate">{about}</span>
          {c.reason && !c.setup_for && (
            <span className="relative z-10">
              <InfoTip id={`why-${c.run}`} name="why this Machine">
                {named(c.reason)}
              </InfoTip>
            </span>
          )}
        </p>
      </div>
      <span className="flex items-center gap-1 text-sm text-busy tabular-nums [&>svg]:size-4 [&>svg]:text-muted-foreground">
        {known(c.started) && <Elapsed since={c.started ?? ""} />}
        <ChevronRight aria-hidden="true" />
      </span>
    </li>
  )
}

function InQueue({ q }: { q: Queued }) {
  return (
    <li data-queued={q.run} className={work}>
      <span
        aria-hidden="true"
        className="grid size-6 place-items-center rounded-full border border-warn/45 bg-warn/10 text-xs font-medium text-warn tabular-nums"
      >
        {q.position}
      </span>
      <div className="min-w-0">
        <span className="sr-only">Number {q.position} in the Queue: </span>
        <code className="block truncate font-mono text-[0.8125rem]" title={q.title}>
          {q.title}
        </code>
      </div>
      <span className="flex items-center gap-1.5 text-sm text-warn tabular-nums [&>svg]:size-3.5">
        <Hourglass aria-hidden="true" />
        <span className="sr-only">waiting for</span>
        <Elapsed since={q.since} />
      </span>
    </li>
  )
}

export function MachineRow({
  m,
  queue,
  busy,
  period,
}: {
  m: Machine
  queue: Queued[]
  busy?: number[]
  period: string
}) {
  const colour = useMachineColour()
  const r = m.report
  const held = heldBack(m)
  const time = busy?.reduce((sum, ms) => sum + ms, 0) ?? 0
  return (
    <li data-machine={m.name} className="px-4 py-4 lg:px-5">
      <div className="grid gap-4 xl:grid-cols-[minmax(0,1.25fr)_minmax(0,2fr)] xl:items-start">
        <div className="grid min-w-0 grid-cols-1 content-start gap-1">
          <div className="flex min-w-0 items-center gap-2">
            <h3 className="min-w-0 text-base font-semibold">
              <Link
                id={`machine-${m.name}`}
                to="/machines"
                search={{ machine: m.name }}
                className="block min-w-0 rounded-sm outline-none hover:underline focus-visible:ring-[3px] focus-visible:ring-ring"
              >
                <MachineName name={m.name} className="max-w-full" />
              </Link>
            </h3>
            <StateBadge m={m} />
            {m.sender && <span className="text-xs text-muted-foreground">this computer</span>}
          </div>
          {held && (
            <p className="text-xs [overflow-wrap:anywhere] text-muted-foreground lg:line-clamp-2">
              {held}
            </p>
          )}
          {r && <Conditions r={r} />}
        </div>
        {r && (
          <div className="grid grid-cols-3 gap-x-4 gap-y-3 sm:grid-cols-4">
            <Gauges r={r} short />
            <div className="hidden min-w-0 content-start gap-1.5 text-xs sm:grid">
              <span className="text-muted-foreground">Busy, last {period}</span>
              <SparkBars values={busy ?? []} colour={colour(m.name)} className="h-5" />
              <span className="font-medium tabular-nums">{time > 0 ? span(time) : "Idle"}</span>
            </div>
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
    </li>
  )
}
