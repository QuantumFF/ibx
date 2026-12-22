import { getRouteApi, Link, useLinkProps } from "@tanstack/react-router"
import { ChevronRight, Server, Zap } from "lucide-react"
import type { ReactNode } from "react"
import { Trouble } from "./alerts"
import type { LoggedRun, Period, Pool as PoolData, Share, Stats } from "./api.gen"
import {
  DurationRange,
  durations,
  Legend,
  Lengths,
  MachineTime,
  outcomes,
  RunsPerBucket,
  ShareBar,
} from "./charts"
import { cn } from "./cn"
import { onward, primary, Tabs, tabLink } from "./controls"
import { count, projectName, share, size, span } from "./format"
import { InfoTip } from "./info"
import { useLive } from "./live"
import { LoggedRunRow, longestOf, newestFirst } from "./logged"
import { Elapsed, MachineRow } from "./machine-row"
import { fullness } from "./meter"
import { useNow } from "./now"
import { usePool } from "./pool-context"
import { card, Empty, fiveTiles, Loading, Moment, PageHead, Panel, Prose, strip } from "./ui"

const route = getRouteApi("/")

export function validatePoolSearch(search: Record<string, unknown>): { period?: string } {
  return typeof search.period === "string" ? { period: search.period } : {}
}

type StatProps = {
  name: string
  title: string
  info: string
  value: ReactNode
  of?: ReactNode
  children?: ReactNode
}

function Stat({ name, title, info, value, of, children }: StatProps) {
  return (
    <li data-stat={name} className="grid min-w-0 content-start gap-1 bg-card p-3 lg:px-5 lg:py-4">
      <div className="flex items-center gap-0.5 text-xs text-muted-foreground">
        <h3 className="truncate">{title}</h3>
        <InfoTip id={`about-${name}`} name={title}>
          {info}
        </InfoTip>
      </div>
      <p className="flex h-7 items-baseline gap-1.5 text-xl leading-7 font-semibold tracking-tight whitespace-nowrap tabular-nums lg:text-2xl">
        {value}
        {of && (
          <span className="text-sm font-normal tracking-normal text-muted-foreground">{of}</span>
        )}
      </p>
      {children && <p className="text-xs text-muted-foreground">{children}</p>}
    </li>
  )
}

const inks = { fine: "", warn: "text-warn", bad: "text-destructive" }

function storageOf(pool: PoolData) {
  const read = pool.machines.flatMap((m) =>
    m.report && m.report.disk_total > 0 ? [{ name: m.name, r: m.report }] : [],
  )
  return {
    free: read.reduce((sum, m) => sum + m.r.disk_free, 0),
    total: read.reduce((sum, m) => sum + m.r.disk_total, 0),
    fullest: read.toSorted((a, b) => b.r.disk_percent - a.r.disk_percent)[0],
    filling: read.filter((m) => fullness(m.r.disk_percent) !== "fine").length,
  }
}

function RightNow({ pool }: { pool: PoolData }) {
  const machines = pool.machines.length
  const unread = pool.queue_error !== "" && pool.queue.length === 0
  const storage = storageOf(pool)
  const full = pool.machines.filter((m) => m.badge.label === "Full").length
  const others = machines - pool.taking - full
  return (
    <section id="now" aria-labelledby="now-heading">
      <h2 id="now-heading" className="sr-only">
        Right now
      </h2>
      <ul className={cn(strip, fiveTiles, "[&_button]:max-md:hidden")}>
        <Stat
          name="going"
          title="Running"
          info="Runs going on the Pool's Machines now, as the Machines that answered report them."
          value={pool.going}
        >
          on {count(pool.busy, "Machine", "Machines")}
        </Stat>
        <Stat
          name="waiting"
          title="Waiting"
          info="Runs in the Queue of a Machine that is full. A Run that waits for several Machines counts once."
          value={unread ? "–" : pool.waiting}
          of={pool.queue_error && !unread ? "or more" : undefined}
        >
          {unread ? (
            "not known"
          ) : pool.oldest ? (
            <>
              longest{" "}
              <span className="whitespace-nowrap">
                <Elapsed since={pool.oldest} />
              </span>
            </>
          ) : (
            "nothing in the Queue"
          )}
        </Stat>
        <Stat
          name="taking"
          title="Taking Runs"
          info="Machines with room for a Run that needs nothing in particular, as the Chooser sees them now. A Machine that can't is paused, holding off or not answering."
          value={pool.taking}
          of={`of ${machines}`}
        >
          {[full > 0 && `${full} full`, others > 0 && `${others} can't`]
            .filter(Boolean)
            .join(", ") || "all have room"}
        </Stat>
        <Stat
          name="cores"
          title="Free cores"
          info="Cores minus the load or the Runs going, whichever is higher, summed over the Machines that answered."
          value={pool.free_cores}
          of={`of ${pool.all_cores}`}
        >
          {share(pool.free_cores, pool.all_cores)}% free
        </Stat>
        <Stat
          name="storage"
          title="Free storage"
          info="Space left on the disks that hold the Mirrors, summed over the Machines that answered."
          value={storage.total > 0 ? size(storage.free) : "–"}
          of={storage.total > 0 ? `of ${size(storage.total)}` : undefined}
        >
          {storage.fullest ? (
            <span className={inks[fullness(storage.fullest.r.disk_percent)]}>
              {storage.filling > 1
                ? `${storage.filling} Machines are nearly full`
                : `${storage.fullest.name} is ${storage.fullest.r.disk_percent}% full`}
            </span>
          ) : (
            "not reported"
          )}
        </Stat>
      </ul>
    </section>
  )
}

function Machines({ pool }: { pool: PoolData }) {
  return (
    <section id="machines" aria-labelledby="machines-heading" className={card}>
      <div className="flex items-center justify-between gap-3 border-b px-4 py-3 lg:px-5">
        <h2 id="machines-heading" className="text-[0.9375rem] font-semibold">
          Machines
        </h2>
        <Link id="machine-settings" to="/machines" className={onward}>
          Machine settings
          <ChevronRight aria-hidden="true" />
        </Link>
      </div>
      <ul className="divide-y">
        {pool.machines.map((m) => (
          <MachineRow key={m.name} m={m} queue={pool.queue.filter((q) => q.machine === m.name)} />
        ))}
      </ul>
    </section>
  )
}

function Totals({ stats }: { stats: Stats }) {
  const t = stats.totals
  const broken = [
    t.failed > 0 && `${t.failed} failed`,
    t.broke > t.lost && count(t.broke - t.lost, "ibx error", "ibx errors"),
    t.lost > 0 && `${t.lost} lost`,
  ].filter(Boolean)
  return (
    <ul className={cn(strip, "grid-cols-2 xl:grid-cols-4")}>
      <Stat
        name="runs"
        title="Runs"
        info="Runs that started in the period, against the same length of time just before it."
        value={t.runs}
      >
        {t.change === 0
          ? "as many as "
          : `${Math.abs(t.change)} ${t.change > 0 ? "more" : "fewer"} than `}
        the {stats.period.label} before
      </Stat>
      <Stat
        name="succeeded"
        title="Succeeded"
        info="The share of the period's Runs whose command exited with 0. A failed Run's command exited with another code; an ibx error is a Run that ibx couldn't finish."
        value={t.runs ? `${t.success_rate}%` : "–"}
      >
        {broken.length > 0 ? broken.join(", ") : "no failures"}
      </Stat>
      <Stat
        name="median"
        title="Median Run"
        info="The middle of the period's Run durations, from start to end, time in the Queue included."
        value={t.runs ? span(t.median_ms) : "–"}
      >
        {t.runs ? `slowest ${span(t.slowest_ms)}` : "no Runs yet"}
      </Stat>
      <Stat
        name="overhead"
        title="ibx overhead"
        info="Connecting over SSH, sending files and bringing changed files back, as a share of the time of the Runs ibx timed."
        value={t.timed ? `${t.overhead_share}%` : "–"}
      >
        {t.timed ? `${span(t.overhead_each_ms)} a Run` : "no timed Runs yet"}
      </Stat>
    </ul>
  )
}

function Rows({ runs, now }: { runs: LoggedRun[]; now: number }) {
  const longest = longestOf(runs)
  return (
    <ul className="-mx-2 grid">
      {newestFirst(runs).map((r) => (
        <LoggedRunRow key={`${r.run}-${r.start}`} run={r} now={now} longest={longest} />
      ))}
    </ul>
  )
}

function Charts({ stats }: { stats: Stats }) {
  const { activity, period, totals } = stats
  if (totals.runs === 0) {
    return null
  }
  return (
    <div className="grid gap-4 xl:grid-cols-2">
      <Panel id="activity" title={`Runs per ${activity.every}`} aside={<Legend items={outcomes} />}>
        <RunsPerBucket activity={activity} period={period.name} />
      </Panel>
      <Panel id="durations" title="How long Runs take" aside={<Legend items={durations} />}>
        <DurationRange activity={activity} period={period.name} />
      </Panel>
      <Panel id="machine-time" title={`Machine time per ${activity.every}`}>
        <MachineTime
          activity={activity}
          period={period.name}
          machines={stats.by_machine.toSorted((a, b) => b.spent_ms - a.spent_ms)}
        />
      </Panel>
      <Panel id="lengths" title="Runs by length" aside={<Legend items={outcomes} />}>
        <Lengths bands={stats.durations} />
      </Panel>
    </div>
  )
}

function Phases({ stats }: { stats: Stats }) {
  const most = Math.max(1, ...stats.phases.map((p) => p.took_ms))
  return (
    <Panel
      id="phases"
      title="Where Run time goes"
      aside={
        <InfoTip id="about-phases" name="Where Run time goes">
          The time of every timed Run in the period, split into the steps ibx takes.
        </InfoTip>
      }
    >
      {stats.phases.length > 0 ? (
        <dl className="grid gap-y-3">
          {stats.phases.map((p) => (
            <div
              key={p.tone}
              className="grid grid-cols-[minmax(0,1fr)_auto_2.5rem] items-center gap-x-3 sm:grid-cols-[9.5rem_minmax(0,1fr)_auto_2.5rem]"
            >
              <dt>{p.name}</dt>
              <ShareBar part={p.took_ms} most={most} className="max-sm:hidden" />
              <dd className="text-right tabular-nums">{span(p.took_ms)}</dd>
              <dd className="text-right text-muted-foreground tabular-nums">
                {p.percent === 0 ? "<1" : p.percent}%
              </dd>
            </div>
          ))}
        </dl>
      ) : (
        <p className="text-muted-foreground">No timed Runs in the last {stats.period.label}.</p>
      )}
    </Panel>
  )
}

function Shares({
  id,
  title,
  shares,
  name,
}: {
  id: string
  title: string
  shares: Share[]
  name: (s: Share) => string
}) {
  const most = Math.max(1, ...shares.map((s) => s.runs))
  return (
    <Panel id={id} title={title}>
      <ul className="grid gap-3.5">
        {shares.map((s) => (
          <li key={s.name} className="grid gap-1.5">
            <div className="flex items-baseline justify-between gap-3">
              <span className="min-w-0 truncate font-medium">{name(s)}</span>
              <span className="shrink-0 tabular-nums">{count(s.runs, "Run", "Runs")}</span>
            </div>
            <ShareBar part={s.runs} failed={s.failed} most={most} />
            <p className="flex justify-between gap-3 text-xs text-muted-foreground tabular-nums">
              <span>median {span(s.median_ms)}</span>
              <span>{s.failed > 0 ? `${s.failed} failed` : "no failures"}</span>
            </p>
          </li>
        ))}
      </ul>
    </Panel>
  )
}

const cell = "py-2.5 pl-4 text-right tabular-nums"

function Commands({ stats, now }: { stats: Stats; now: number }) {
  const most = Math.max(1, ...stats.commands.map((c) => c.runs))
  return (
    <Panel id="commands" title="Commands run most">
      <table className="w-full table-fixed">
        <thead className="border-b text-xs text-muted-foreground [&_th]:pb-2 [&_th]:font-normal">
          <tr>
            <th scope="col" className="text-left">
              Command
            </th>
            <th scope="col" className="w-14 pl-4 text-right sm:w-36 sm:text-left xl:w-80">
              Runs
            </th>
            <th scope="col" className="w-16 pl-4 text-right sm:w-20">
              Failed
            </th>
            <th scope="col" className="w-24 pl-4 text-right sm:w-28">
              Median
            </th>
            <th scope="col" className="hidden w-28 pl-4 text-right sm:table-cell">
              In all
            </th>
            <th scope="col" className="hidden w-28 pl-4 text-right sm:table-cell">
              Last
            </th>
          </tr>
        </thead>
        <tbody className="divide-y">
          {stats.commands.map((c) => (
            <tr key={c.name}>
              <th scope="row" className="py-2.5 text-left font-normal">
                <Link
                  to="/runs"
                  search={{ command: c.name }}
                  title={c.name}
                  className="block truncate rounded-sm font-mono text-[0.8125rem] outline-none hover:underline focus-visible:ring-[3px] focus-visible:ring-ring"
                >
                  {c.name}
                </Link>
              </th>
              <td className={cn(cell, "sm:text-left")}>
                <span className="flex items-center justify-end gap-2 sm:justify-start">
                  <span className="sm:w-7">{c.runs}</span>
                  <ShareBar
                    part={c.runs}
                    failed={c.failed}
                    most={most}
                    className="hidden flex-1 sm:flex"
                  />
                </span>
              </td>
              <td className={cn(cell, c.failed === 0 && "text-muted-foreground")}>
                {c.failed_percent}%
              </td>
              <td className={cell}>{span(c.median_ms)}</td>
              <td className={cn(cell, "hidden sm:table-cell")}>{span(c.spent_ms)}</td>
              <td className={cn(cell, "hidden text-muted-foreground sm:table-cell")}>
                <Moment time={c.last} now={now} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </Panel>
  )
}

function KeptHere({ stats }: { stats: Stats }) {
  return (
    <Panel
      id="kept"
      title="Kept on this computer"
      aside={
        <Link id="all-kept" to="/runs" search={{ kind: "local" }} className={onward}>
          All {stats.totals.kept_here} commands
          <ChevronRight aria-hidden="true" />
        </Link>
      }
    >
      <ul className="-my-2 divide-y">
        {stats.kept.map((k) => (
          <li key={k.name} className="flex items-baseline justify-between gap-3 py-2">
            <span className="line-clamp-2 min-w-0 [overflow-wrap:anywhere]" title={k.name}>
              <Prose text={k.name} />
            </span>
            <span className="shrink-0 font-medium tabular-nums">{k.runs}</span>
          </li>
        ))}
      </ul>
    </Panel>
  )
}

function PeriodChip({
  period,
  first,
  chosen,
}: {
  period: Period
  first: boolean
  chosen: boolean
}) {
  const link = useLinkProps({
    to: "/",
    search: first ? {} : { period: period.name },
    resetScroll: false,
  })
  return (
    <a
      {...link}
      aria-current={chosen ? "page" : undefined}
      data-chosen={chosen}
      className={tabLink}
    >
      {period.label}
    </a>
  )
}

function Periods({ stats, chosen }: { stats: Stats; chosen: string }) {
  return (
    <Tabs label="Period">
      {stats.periods.map((p, i) => (
        <PeriodChip key={p.name} period={p} first={i === 0} chosen={p.name === chosen} />
      ))}
    </Tabs>
  )
}

function Recent({ stats, now }: { stats: Stats; now: number }) {
  return (
    <Panel
      id="recent"
      title="Recent Runs"
      className="@container"
      aside={
        <Link id="search-log" to="/runs" className={onward}>
          All Runs
          <ChevronRight aria-hidden="true" />
        </Link>
      }
    >
      <Rows runs={stats.recent} now={now} />
    </Panel>
  )
}

function Failures({ stats, now }: { stats: Stats; now: number }) {
  if (stats.failures.length === 0) {
    return null
  }
  return (
    <Panel
      id="failures"
      title="Latest failures"
      className="@container"
      aside={
        <Link id="all-failures" to="/runs" search={{ exit: "failed" }} className={onward}>
          All failures
          <ChevronRight aria-hidden="true" />
        </Link>
      }
    >
      <Rows runs={stats.failures} now={now} />
    </Panel>
  )
}

function Past({ stats, chosen, now }: { stats: Stats; chosen: string; now: number }) {
  return (
    <section
      aria-labelledby="stats-heading"
      aria-busy={stats.period.name !== chosen}
      id="stats"
      className="grid gap-4 aria-busy:opacity-60"
    >
      <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
        <h2 id="stats-heading" className="text-lg font-semibold tracking-tight">
          Last {stats.period.label}
        </h2>
        <Periods stats={stats} chosen={chosen} />
      </div>
      {stats.totals.runs > 0 ? (
        <Totals stats={stats} />
      ) : (
        <div className={card}>
          <Empty icon={Zap} title={`No Runs in the last ${stats.period.label}`} />
        </div>
      )}
      <Charts stats={stats} />
      {stats.totals.runs > 0 && (
        <>
          <Failures stats={stats} now={now} />
          <Commands stats={stats} now={now} />
          <div className="grid gap-4 lg:grid-cols-2">
            <Shares
              id="by-project"
              title="By Project"
              shares={stats.by_project}
              name={(s) => projectName(s.name)}
            />
            <Shares id="by-agent" title="By agent" shares={stats.by_agent} name={(s) => s.name} />
            <Phases stats={stats} />
            {stats.kept.length > 0 && <KeptHere stats={stats} />}
          </div>
        </>
      )}
    </section>
  )
}

export function Pool() {
  const { period } = route.useSearch()
  const pool = usePool()
  const live = useLive<Stats>(`/api/stats?${new URLSearchParams(period ? { period } : {})}`)
  const now = useNow()
  const stats = live.data
  const asked = stats?.periods.find((each) => each.name === period)
  const p = pool.data
  const ran = stats && stats.recent.length > 0
  return (
    <>
      <PageHead title="Pool" />
      <div className="grid gap-4">
        {p ? <Trouble what="the Run log" live={live} /> : <Trouble what="the Pool" live={pool} />}
        {!p && !pool.problem && <Loading what="the Pool" tiles={5} rows={5} />}
        {p?.machines.length === 0 && (
          <section id="machines" aria-label="Machines" className={card}>
            <Empty icon={Server} title="The Pool has no Machines">
              <Link
                id="add-machine"
                to="/machines"
                search={{ add: "true" }}
                className={cn(primary, "mt-2")}
              >
                Add a Machine
              </Link>
            </Empty>
          </section>
        )}
        {p && p.machines.length > 0 && (
          <>
            <RightNow pool={p} />
            <Machines pool={p} />
          </>
        )}
        {ran && <Recent stats={stats} now={now} />}
        {ran && <Past stats={stats} chosen={(asked ?? stats.period).name} now={now} />}
      </div>
    </>
  )
}
