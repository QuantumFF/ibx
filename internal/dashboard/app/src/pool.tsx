import { getRouteApi, Link, useLinkProps } from "@tanstack/react-router"
import {
  Activity,
  ArrowRight,
  ChevronRight,
  CircleCheck,
  Cpu,
  Gauge,
  HardDrive,
  Hourglass,
  type LucideIcon,
  Server,
  ShieldCheck,
  Timer,
  TrendingDown,
  TrendingUp,
  WifiOff,
  Zap,
} from "lucide-react"
import type { ReactNode } from "react"
import type { LoggedRun, Period, Pool as PoolData, Share, Stats } from "./api.gen"
import {
  DurationTrend,
  Key,
  Legend,
  Lengths,
  MachineTime,
  outcomes,
  RunsPerBucket,
  Shareline,
  SparkBars,
  trend,
} from "./charts"
import { cn } from "./cn"
import { button, onward, primary } from "./controls"
import { count, projectName, share, size, span } from "./format"
import { InfoTip } from "./info"
import { useLive } from "./live"
import { LoggedRunRow, longestOf, newestFirst, phaseColour } from "./logged"
import { Elapsed, MachineRow } from "./machine-row"
import { useNow } from "./now"
import { useMachineColour, usePool } from "./pool-context"
import { Callout, card, Empty, Loading, MachineName, Moment, PageHead, Panel, Prose } from "./ui"

const route = getRouteApi("/")

export function validatePoolSearch(search: Record<string, unknown>): { period?: string } {
  return typeof search.period === "string" ? { period: search.period } : {}
}

function Attention({ pool }: { pool: PoolData }) {
  const noRoom = pool.machines.length > 0 && pool.taking === 0
  if (!pool.approvals && !pool.approvals_error && !pool.queue_error && !noRoom) {
    return null
  }
  return (
    <div id="attention" className="grid gap-2">
      {pool.approvals > 0 && (
        <Callout
          tone="warn"
          icon={ShieldCheck}
          action={
            <Link id="review-approvals" to="/approvals" className={cn(button, "h-8 px-3")}>
              Review
              <ArrowRight aria-hidden="true" />
            </Link>
          }
        >
          <strong className="font-semibold">
            {count(pool.approvals, "approval waits", "approvals wait")} for you
          </strong>
        </Callout>
      )}
      {noRoom && (
        <Callout tone="warn" icon={Hourglass}>
          <strong className="font-semibold">No Machine has room for a new Run</strong>
        </Callout>
      )}
      {pool.queue_error && (
        <Callout tone="bad" icon={WifiOff} alert>
          <strong className="font-semibold">Not every Machine answered.</strong> {pool.queue_error}
        </Callout>
      )}
      {pool.approvals_error && (
        <Callout tone="bad">ibx couldn't read the approvals: {pool.approvals_error}</Callout>
      )}
    </div>
  )
}

type StatProps = {
  name: string
  title: string
  icon: LucideIcon
  info: string
  value: ReactNode
  of?: ReactNode
  to?: "/queue" | "/runs"
  children?: ReactNode
  chart?: ReactNode
}

function Stat({ name, title, icon: Icon, info, value, of, children, chart }: StatProps) {
  return (
    <li data-stat={name} className={cn(card, "grid content-start gap-1.5 p-3.5 lg:p-4")}>
      <div className="flex items-center gap-1.5 text-xs text-muted-foreground [&>svg]:size-3.5">
        <Icon aria-hidden="true" />
        <h3>{title}</h3>
        <span className="ml-auto">
          <InfoTip id={`about-${name}`} name={title}>
            {info}
          </InfoTip>
        </span>
      </div>
      <p className="flex h-7 items-baseline gap-1.5 text-2xl leading-7 font-semibold tracking-tight tabular-nums">
        {value}
        {of && (
          <span className="text-sm font-normal tracking-normal text-muted-foreground">{of}</span>
        )}
      </p>
      {children && <p className="min-h-4 text-xs text-muted-foreground">{children}</p>}
      {chart && <div className="mt-1.5 self-end">{chart}</div>}
    </li>
  )
}

function storageOf(pool: PoolData) {
  const read = pool.machines.flatMap((m) =>
    m.report && m.report.disk_total > 0 ? [{ name: m.name, r: m.report }] : [],
  )
  const fullest = read.toSorted((a, b) => b.r.disk_percent - a.r.disk_percent)[0]
  return {
    free: read.reduce((sum, m) => sum + m.r.disk_free, 0),
    total: read.reduce((sum, m) => sum + m.r.disk_total, 0),
    fullest,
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
      <ul className="grid grid-cols-6 gap-2 md:grid-cols-5 md:gap-3 [&>li]:max-md:col-span-2 [&>li]:max-md:p-3 [&>li:nth-child(n+4)]:max-md:col-span-3 [&_button]:max-md:hidden [&_h3+span]:max-md:hidden">
        <Stat
          name="going"
          title="Running"
          icon={Activity}
          info="Runs going on the Pool's Machines now, as the Machines that answered report them."
          value={pool.going}
        >
          on {pool.busy} of {count(machines, "Machine", "Machines")}
        </Stat>
        <Stat
          name="waiting"
          title="Waiting"
          icon={Hourglass}
          info="Runs in the Queue of a Machine that is full. A Run that waits for several Machines counts once."
          value={unread ? "–" : pool.waiting}
          of={pool.queue_error && !unread ? "or more" : undefined}
        >
          {unread ? (
            "not every Machine answered"
          ) : pool.oldest ? (
            <>
              longest for <Elapsed since={pool.oldest} />
            </>
          ) : (
            "nothing in the Queue"
          )}
        </Stat>
        <Stat
          name="taking"
          title="Taking Runs"
          icon={Server}
          info="Machines with room for a Run that needs nothing in particular, as the Chooser sees them now."
          value={pool.taking}
          of={`of ${machines}`}
        >
          {[full > 0 && `${full} full`, others > 0 && `${others} not taking Runs`]
            .filter(Boolean)
            .join(", ") || "every Machine has room"}
        </Stat>
        <Stat
          name="cores"
          title="Free cores"
          icon={Cpu}
          info="Cores minus the load or the Runs going, whichever is higher, summed over the Machines that answered."
          value={pool.free_cores}
          of={`of ${pool.all_cores}`}
        >
          {share(pool.free_cores, pool.all_cores)}% of the Pool
        </Stat>
        <Stat
          name="storage"
          title="Free storage"
          icon={HardDrive}
          info="Space left on the disks that hold the Mirrors, summed over the Machines that answered."
          value={storage.total > 0 ? size(storage.free) : "–"}
          of={storage.total > 0 ? `of ${size(storage.total)}` : undefined}
        >
          {storage.fullest ? (
            <span className={cn(storage.fullest.r.disk_percent >= 90 && "text-warn")}>
              {storage.fullest.name} is {storage.fullest.r.disk_percent}% full
            </span>
          ) : (
            "not reported"
          )}
        </Stat>
      </ul>
    </section>
  )
}

function Machines({ pool, stats }: { pool: PoolData; stats?: Stats }) {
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
          <MachineRow
            key={m.name}
            m={m}
            queue={pool.queue.filter((q) => q.machine === m.name)}
            busy={stats?.activity.columns.map((c) => c.busy_ms[m.name] ?? 0)}
            period={stats?.period.label ?? "24 hours"}
          />
        ))}
      </ul>
    </section>
  )
}

function Totals({ stats }: { stats: Stats }) {
  const t = stats.totals
  const columns = stats.activity.columns
  const lost = t.lost > 0 ? `, ${t.lost} lost` : ""
  return (
    <ul className="grid grid-cols-2 gap-3 xl:grid-cols-4">
      <Stat
        name="runs"
        title="Runs"
        icon={Zap}
        info="Runs that started in the period, against the same length of time just before it."
        value={t.runs}
        chart={
          <SparkBars values={columns.map((c) => c.succeeded + c.failed)} colour="var(--busy)" />
        }
      >
        <span
          className={cn(
            "[&>svg]:mr-1 [&>svg]:inline [&>svg]:size-3 [&>svg]:align-[-1.5px]",
            t.change > 0 && "text-ok",
            t.change < 0 && "text-warn",
          )}
        >
          {t.change > 0 && <TrendingUp aria-hidden="true" />}
          {t.change < 0 && <TrendingDown aria-hidden="true" />}
          {t.change === 0
            ? "as many as"
            : `${Math.abs(t.change)} ${t.change > 0 ? "more" : "fewer"}`}
        </span>{" "}
        {t.change !== 0 && "than "}the {stats.period.label} before
      </Stat>
      <Stat
        name="succeeded"
        title="Succeeded"
        icon={CircleCheck}
        info="The share of the period's Runs whose command exited with 0. A failed Run's command exited with another code; an ibx error is a Run that ibx couldn't finish. The bars show failures."
        value={t.runs ? `${t.success_rate}%` : "–"}
        chart={<SparkBars values={columns.map((c) => c.failed)} colour="var(--destructive)" />}
      >
        {t.failed + t.broke === 0 ? (
          "no failures"
        ) : (
          <>
            <span className="mr-1.5 inline-block align-[-1px]">
              <Key mark="hatched" colour="var(--destructive)" />
            </span>
            {t.failed} failed
            {t.broke > 0 && `, ${count(t.broke, "ibx error", "ibx errors")}`}
            {lost}
          </>
        )}
      </Stat>
      <Stat
        name="median"
        title="Median Run"
        icon={Timer}
        info="The middle of the period's Run durations, from start to end, time in the Queue included."
        value={t.runs ? span(t.median_ms) : "–"}
        chart={<SparkBars values={columns.map((c) => c.median_ms)} colour="var(--phase-command)" />}
      >
        {t.runs ? `slowest ${span(t.slowest_ms)}` : "no Runs yet"}
      </Stat>
      <Stat
        name="overhead"
        title="ibx overhead"
        icon={Gauge}
        info="Connecting over SSH, sending files and bringing changed files back, as a share of the time of the Runs ibx timed."
        value={t.timed ? `${t.overhead_share}%` : "–"}
        chart={
          <div className="grid h-8 items-end">
            <Shareline
              className="h-2"
              label={`${t.overhead_share}% overhead`}
              parts={[
                { key: "ibx", share: t.overhead_share, colour: "var(--phase-push)" },
                { key: "rest", share: 100 - t.overhead_share, colour: "var(--secondary)" },
              ]}
            />
          </div>
        }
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
  const colour = useMachineColour()
  const { activity, period, totals } = stats
  const machines = stats.by_machine.map((m) => m.name)
  if (totals.runs === 0) {
    return null
  }
  return (
    <>
      <div className="grid gap-4 xl:grid-cols-2">
        <Panel
          id="activity"
          title={`Runs per ${activity.every}`}
          aside={<Legend items={outcomes} />}
        >
          <RunsPerBucket activity={activity} period={period.name} />
        </Panel>
        <Panel
          id="machine-time"
          title={`Machine time per ${activity.every}`}
          aside={<Legend items={machines.map((m) => ({ label: m, colour: colour(m) }))} />}
        >
          <MachineTime activity={activity} period={period.name} machines={machines} />
        </Panel>
      </div>
      <div className="grid gap-4 xl:grid-cols-2">
        <Panel id="durations" title="How long Runs take" aside={<Legend items={trend} />}>
          <DurationTrend activity={activity} period={period.name} />
        </Panel>
        <Panel id="lengths" title="Runs by length" aside={<Legend items={outcomes} />}>
          <Lengths bands={stats.durations} />
        </Panel>
      </div>
    </>
  )
}

function Phases({ stats }: { stats: Stats }) {
  const colours = (tone: string) => phaseColour[tone] ?? "var(--muted-foreground)"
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
        <div className="grid gap-4">
          <Shareline
            label={stats.phases.map((p) => `${p.name} ${p.percent}%`).join(", ")}
            parts={stats.phases.map((p) => ({
              key: p.tone,
              share: p.took_ms,
              colour: colours(p.tone),
            }))}
          />
          <dl className="grid gap-y-2.5">
            {stats.phases.map((p) => (
              <div key={p.tone} className="flex items-center gap-2">
                <span
                  aria-hidden="true"
                  className="size-2 rounded-[3px]"
                  style={{ background: colours(p.tone) }}
                />
                <dt className="text-muted-foreground">{p.name}</dt>
                <dd className="ml-auto tabular-nums">
                  {span(p.took_ms)}
                  <span className="ml-2 inline-block w-9 text-right text-muted-foreground">
                    {p.percent}%
                  </span>
                </dd>
              </div>
            ))}
          </dl>
        </div>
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
  name: (s: Share) => ReactNode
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
            <span
              aria-hidden="true"
              className="flex h-1.5 overflow-hidden rounded-full bg-secondary"
            >
              <span
                className="bg-busy"
                style={{ width: `${((s.runs - s.failed) / most) * 100}%` }}
              />
              <span className="bg-failed" style={{ width: `${(s.failed / most) * 100}%` }} />
            </span>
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
                  <span aria-hidden="true" className="hidden h-1.5 flex-1 sm:block">
                    <span
                      className="block h-full rounded-full bg-busy"
                      style={{ width: `${(c.runs / most) * 100}%` }}
                    />
                  </span>
                </span>
              </td>
              <td className={cn(cell, c.failed > 0 ? "text-destructive" : "text-muted-foreground")}>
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
  const most = Math.max(1, ...stats.kept.map((k) => k.runs))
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
      <ul className="grid gap-3">
        {stats.kept.map((k) => (
          <li key={k.name} className="grid gap-1.5">
            <div className="flex items-baseline justify-between gap-3">
              <span className="line-clamp-2 min-w-0 [overflow-wrap:anywhere]" title={k.name}>
                <Prose text={k.name} />
              </span>
              <span className="shrink-0 font-medium tabular-nums">{k.runs}</span>
            </div>
            <span aria-hidden="true" className="h-1 rounded-full bg-secondary">
              <span
                className="block h-full rounded-full bg-muted-foreground"
                style={{ width: `${(k.runs / most) * 100}%` }}
              />
            </span>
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
      className="rounded-md px-3 py-1.5 text-muted-foreground outline-none hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring data-[chosen=true]:bg-primary data-[chosen=true]:font-medium data-[chosen=true]:text-primary-foreground"
    >
      {period.label}
    </a>
  )
}

function Periods({ stats, chosen }: { stats: Stats; chosen: string }) {
  return (
    <nav aria-label="Period" className="flex w-fit gap-0.5 rounded-lg border bg-card p-0.5">
      {stats.periods.map((p, i) => (
        <PeriodChip key={p.name} period={p} first={i === 0} chosen={p.name === chosen} />
      ))}
    </nav>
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
          <div className="grid gap-4 md:grid-cols-3">
            <Shares
              id="by-machine"
              title="By Machine"
              shares={stats.by_machine}
              name={(s) => <MachineName name={s.name} />}
            />
            <Shares
              id="by-project"
              title="By Project"
              shares={stats.by_project}
              name={(s) => projectName(s.name)}
            />
            <Shares id="by-agent" title="By agent" shares={stats.by_agent} name={(s) => s.name} />
          </div>
          <Commands stats={stats} now={now} />
          <div className={cn("grid gap-4", stats.kept.length > 0 && "lg:grid-cols-2")}>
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
  const same = pool.problem !== "" && pool.problem === live.problem
  const problems = [
    { what: same ? "the Pool or the Run log" : "the Pool", why: pool.problem },
    { what: "the Run log", why: same ? "" : live.problem },
  ].filter(({ why }) => why)
  return (
    <>
      <PageHead title="Pool" />
      <div className="grid gap-4">
        {problems.map(({ what, why }) => (
          <Callout key={what} tone="bad" alert>
            <strong className="font-semibold">ibx couldn't read {what}.</strong> {why}
          </Callout>
        ))}
        {!p && pool.problem && (
          <section aria-label="Pool" className={card}>
            <Empty icon={WifiOff} title="Nothing to show yet">
              ibx keeps trying, and the Machines show here once it can read the Pool.
            </Empty>
          </section>
        )}
        {p && <Attention pool={p} />}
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
            <Machines pool={p} stats={stats} />
          </>
        )}
        {ran && <Recent stats={stats} now={now} />}
        {ran && <Past stats={stats} chosen={(asked ?? stats.period).name} now={now} />}
      </div>
    </>
  )
}
