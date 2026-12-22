import { Link } from "@tanstack/react-router"
import { Button } from "@ui-sdk/react/button"
import { ArrowDown, ArrowUp, ArrowUpToLine, ListChecks, type LucideIcon } from "lucide-react"
import { useAct } from "./act"
import { Trouble } from "./alerts"
import type { Machine, Move, Queued } from "./api.gen"
import { cn } from "./cn"
import { outlinedIconButton, smallButton } from "./controls"
import { count, shortPath } from "./format"
import { InfoTip } from "./info"
import { useLive } from "./live"
import { Elapsed, StateBadge } from "./machine-row"
import { usePool } from "./pool-context"
import { Aside, card, Empty, Loading, PageHead, Prose, Words } from "./ui"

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

type MoveProps = {
  q: Queued
  icon: LucideIcon
  label: string
  name: string
  to: number
  stuck: boolean
  className: string
  children?: string
}

function MoveButton({ q, icon: Icon, label, name, to, stuck, className, children }: MoveProps) {
  const act = useAct()
  const request: Move = { run: q.run, position: to }
  return (
    <Button
      id={`move-${name}-${q.machine}-${q.run}`}
      className={className}
      title={label}
      disabled={stuck}
      focusableWhenDisabled
      onClick={() => act("/api/queue/move", request)}
    >
      <Icon aria-hidden="true" />
      {children && <span aria-hidden="true">{children}</span>}
      <span className="sr-only">
        {label}: {q.title}, now number {q.position} for {q.machine}
      </span>
    </Button>
  )
}

const step = cn(outlinedIconButton, "h-8 w-10 focus-visible:z-10 max-sm:h-11 max-sm:w-12")

function QueuedRow({ q, first, last }: { q: Queued; first: boolean; last: boolean }) {
  return (
    <li
      data-queued={q.run}
      className="grid grid-cols-[auto_minmax(0,1fr)] items-start gap-x-3 gap-y-3 px-4 py-4 sm:grid-cols-[auto_minmax(0,1fr)_auto] sm:items-center lg:px-5"
    >
      <span
        data-position
        className="grid size-8 place-items-center rounded-full border text-muted-foreground tabular-nums"
      >
        <span>
          <span className="sr-only">Number </span>
          {q.position}
        </span>
      </span>
      <div className="grid min-w-0 grid-cols-1 gap-1">
        <code
          data-command
          title={q.title}
          className="font-mono text-[0.8125rem] leading-snug font-medium max-sm:line-clamp-2 sm:block sm:truncate"
        >
          <Words text={q.title} />
        </code>
        <p className="flex min-w-0 flex-wrap items-baseline gap-x-1.5 gap-y-0.5 text-xs text-muted-foreground">
          <span data-reason title={q.reason} className="text-foreground tabular-nums">
            waiting <Elapsed since={q.since} />
          </span>
          {q.from && (
            <>
              <span aria-hidden="true">·</span>
              <span>from {q.from}</span>
            </>
          )}
          {q.checkout && (
            <>
              <span aria-hidden="true" className="max-sm:hidden">
                ·
              </span>
              <span className="max-w-full truncate max-sm:w-full" title={q.checkout}>
                {shortPath(q.checkout)}
              </span>
            </>
          )}
        </p>
        {!q.reason.startsWith(`${q.machine} is full`) && (
          <p className="text-xs [overflow-wrap:anywhere] text-muted-foreground">
            <span className="sr-only">Why it waits: </span>
            <Prose text={q.reason} />
          </p>
        )}
      </div>
      <div className="col-start-2 flex gap-2 sm:col-start-3">
        <MoveButton
          q={q}
          icon={ArrowUpToLine}
          label="Move to first"
          name="first"
          to={1}
          stuck={first}
          className={cn(smallButton, "max-sm:h-11")}
        >
          First
        </MoveButton>
        <div className="flex">
          <MoveButton
            q={q}
            icon={ArrowUp}
            label="Move up"
            name="up"
            to={q.position - 1}
            stuck={first}
            className={cn(step, "rounded-r-none")}
          />
          <MoveButton
            q={q}
            icon={ArrowDown}
            label="Move down"
            name="down"
            to={q.position + 1}
            stuck={last}
            className={cn(step, "-ml-px rounded-l-none")}
          />
        </div>
      </div>
    </li>
  )
}

function takenUp(m?: Machine) {
  const r = m?.report
  if (!r) {
    return ""
  }
  return r.run_limit
    ? `, ${r.going} of ${r.run_limit} allowed Runs going`
    : `, ${count(r.going, "Run", "Runs")} going on ${r.cores} cores`
}

function MachineQueueCard({ machine, runs }: MachineQueue) {
  const m = usePool().data?.machines.find((each) => each.name === machine)
  return (
    <section aria-labelledby={`queue-${machine}`} data-queue={machine} className={card}>
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 border-b px-4 py-3 lg:px-5">
        <div className="flex items-baseline gap-3">
          <h2 id={`queue-${machine}`} className="text-[0.9375rem] font-semibold">
            {machine}
          </h2>
          {m && <StateBadge m={m} />}
        </div>
        <p className="text-xs text-muted-foreground">
          {runs.length} waiting{takenUp(m)}
        </p>
      </div>
      <ol className="divide-y">
        {runs.map((q, i) => (
          <QueuedRow key={q.run} q={q} first={i === 0} last={i === runs.length - 1} />
        ))}
      </ol>
    </section>
  )
}

export function Queue() {
  const live = useLive<Queued[] | null>("/api/queue")
  const pool = usePool().data
  const queued = live.data === null ? [] : live.data
  const silent = live.problem
    ? (pool?.machines ?? []).filter((m) => !m.reached).map((m) => m.name)
    : []
  return (
    <>
      <PageHead
        title={
          <span className="inline-flex items-center gap-2">
            Queue
            <InfoTip id="about-queue" name="the Queue">
              Each Machine takes the Runs waiting for it in this order. A Run that waits for several
              Machines moves in all of their Queues at once.
            </InfoTip>
          </span>
        }
      />
      <div className="grid gap-4">
        {!queued && <Trouble what="the Queue" live={live} />}
        {!queued && !live.problem && <Loading what="the Queue" />}
        {queued?.length === 0 && (
          <section aria-label="Queue" className={card}>
            <Empty icon={ListChecks} title="No Runs are waiting">
              {pool && pool.machines.length > 0 && (
                <>
                  {count(pool.going, "Run is", "Runs are")} going, and {pool.taking} of{" "}
                  {count(pool.machines.length, "Machine", "Machines")} can take more.{" "}
                  <Link to="/" className="text-foreground underline underline-offset-4">
                    See the Pool
                  </Link>
                </>
              )}
            </Empty>
          </section>
        )}
        {byMachine(queued ?? []).map((q) => (
          <MachineQueueCard key={q.machine} {...q} />
        ))}
        {queued && silent.length > 0 && (
          <Aside>
            {silent.join(" and ")} {silent.length === 1 ? "doesn't" : "don't"} answer, so Runs
            waiting there aren't listed.
          </Aside>
        )}
      </div>
    </>
  )
}
