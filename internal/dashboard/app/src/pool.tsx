import { getRouteApi, Link, useLinkProps } from "@tanstack/react-router"
import {
  Activity,
  BatteryCharging,
  BatteryMedium,
  CircleCheck,
  Cpu,
  Gauge,
  Hourglass,
  type LucideIcon,
  Monitor,
  Pause,
  Plug,
  Server,
  ShieldCheck,
  Timer,
  TrendingDown,
  TrendingUp,
  TriangleAlert,
  User,
  WifiOff,
  Zap,
} from "lucide-react"
import type { ReactNode } from "react"
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts"
import type { Machine, Period, Pool as PoolData, Share, Stats } from "./api.gen"
import { type ChartConfig, ChartContainer, ChartTooltip, ChartTooltipContent } from "./chart"
import { cn } from "./cn"
import { ago, clock, count, exit, signed, size, span, when } from "./format"
import { InfoTip } from "./info"
import { LiveState, useLive } from "./live"
import { LoggedRunRow, outcomeDot, outcomeText, PhaseLegend, phaseFill } from "./logged"
import { LabelledMeter } from "./meter"
import { useNow } from "./now"

const route = getRouteApi("/")

export function validatePoolSearch(search: Record<string, unknown>): { period?: string } {
  return typeof search.period === "string" ? { period: search.period } : {}
}

const card = "rounded-xl border bg-card p-4 text-card-foreground lg:p-5"
const sectionLink =
  "text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"

const badgeTone: Record<string, string> = {
  ok: "border-ok/40 text-ok",
  bad: "border-destructive/45 text-destructive",
  busy: "border-busy/45 text-busy",
  warn: "border-warn/45 text-warn",
  idle: "border-border text-muted-foreground",
}

const dotTone: Record<string, string> = {
  ok: "bg-ok",
  bad: "bg-destructive",
  busy: "bg-busy",
  warn: "bg-warn",
  idle: "bg-muted-foreground",
}

function SectionHead({ id, title, children }: { id: string; title: string; children?: ReactNode }) {
  return (
    <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
      <h2 id={id} className="text-lg font-semibold">
        {title}
      </h2>
      {children}
    </div>
  )
}

function Empty({ children }: { children: ReactNode }) {
  return <p className="text-muted-foreground">{children}</p>
}

function Callout({
  tone,
  icon: Icon,
  alert = false,
  children,
}: {
  tone: "warn" | "bad"
  icon: LucideIcon
  alert?: boolean
  children: ReactNode
}) {
  return (
    <p
      role={alert ? "alert" : undefined}
      className={cn(
        "flex gap-3 rounded-xl border px-4 py-3 [&>svg]:mt-0.5 [&>svg]:size-5 [&>svg]:shrink-0",
        tone === "warn" ? "border-warn/40 bg-warn/8" : "border-destructive/45 bg-destructive/10",
      )}
    >
      <Icon aria-hidden="true" />
      <span>{children}</span>
    </p>
  )
}

function Attention({ pool }: { pool: PoolData }) {
  const noRoom = pool.machines.length > 0 && pool.taking === 0
  if (!pool.approvals && !pool.approvals_error && !pool.queue_error && !noRoom) {
    return null
  }
  return (
    <div id="attention" className="grid gap-2">
      {pool.approvals > 0 && (
        <Callout tone="warn" icon={ShieldCheck}>
          <strong>
            {pool.approvals === 1
              ? "1 approval waits for you."
              : `${pool.approvals} approvals wait for you.`}
          </strong>{" "}
          Runs that need {pool.approvals === 1 ? "it" : "them"} wait until a person answers.{" "}
          <a id="review-approvals" href="/approvals" className="underline underline-offset-4">
            Review the approvals
          </a>
        </Callout>
      )}
      {pool.approvals_error && (
        <Callout tone="bad" icon={TriangleAlert}>
          ibx couldn't read what waits for approval: {pool.approvals_error}
        </Callout>
      )}
      {pool.queue_error && (
        <Callout tone="bad" icon={WifiOff} alert>
          Not every Machine answered: {pool.queue_error}
        </Callout>
      )}
      {noRoom && (
        <Callout tone="warn" icon={Hourglass}>
          No Machine has room for a new Run right now. Each Machine's card says why.
        </Callout>
      )}
    </div>
  )
}

function Stat({
  name,
  title,
  icon: Icon,
  info,
  value,
  of,
  children,
}: {
  name: string
  title: string
  icon: LucideIcon
  info?: { id: string; text: string }
  value: ReactNode
  of?: string
  children: ReactNode
}) {
  return (
    <li data-stat={name} className={cn(card, "grid content-start gap-2")}>
      <div className="flex items-center gap-2 text-muted-foreground [&>svg]:size-4">
        <Icon aria-hidden="true" />
        <h3 className="text-sm font-medium">{title}</h3>
        {info && (
          <span className="ml-auto">
            <InfoTip id={info.id} name={title}>
              {info.text}
            </InfoTip>
          </span>
        )}
      </div>
      <p className="text-3xl font-semibold tracking-tight tabular-nums">
        {value}
        {of && <span className="text-lg text-muted-foreground">{of}</span>}
      </p>
      <p className="text-sm text-muted-foreground">{children}</p>
    </li>
  )
}

function Figures({ pool, stats, now }: { pool?: PoolData; stats?: Stats; now: number }) {
  const machines = pool?.machines.length ?? 0
  const totals = stats?.totals
  const label = stats?.period.label ?? ""
  return (
    <section id="stats" aria-labelledby="stats-heading">
      <h2 id="stats-heading" className="sr-only">
        At a glance
      </h2>
      <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <Stat
          name="going"
          title="Running now"
          icon={Activity}
          info={{
            id: "about-going",
            text: "Runs going on the Pool's Machines now, as the Machines that answered report them.",
          }}
          value={pool?.going ?? "–"}
        >
          on {pool?.busy ?? 0} of {count(machines, "Machine", "Machines")}
        </Stat>
        <Stat
          name="waiting"
          title="Waiting"
          icon={Hourglass}
          info={{
            id: "about-waiting",
            text: "Runs in the Queue of a Machine that is full. A Run that waits for several Machines counts once.",
          }}
          value={pool && !(pool.queue_error && pool.queue.length === 0) ? pool.waiting : "–"}
          of={pool?.queue_error && pool.queue.length > 0 ? "+" : undefined}
        >
          {pool?.oldest
            ? `the oldest since ${clock(pool.oldest)}, ${ago(pool.oldest, now)}`
            : pool?.queue_error
              ? "not every Machine answered, so ibx can't count them"
              : "Nothing waits"}
        </Stat>
        <Stat
          name="taking"
          title="Taking Runs"
          icon={Server}
          info={{
            id: "about-taking",
            text: "Machines with room for a Run that needs nothing in particular, as the Chooser sees them now.",
          }}
          value={pool?.taking ?? "–"}
          of={`/${machines}`}
        >
          {pool?.reached ?? 0} answered{pool?.paused ? `, ${pool.paused} Paused` : ""}
        </Stat>
        <Stat
          name="cores"
          title="Free cores"
          icon={Cpu}
          info={{
            id: "about-cores",
            text: "Cores minus the load or the Runs going, whichever is higher, summed over the Machines that answered.",
          }}
          value={pool?.free_cores ?? "–"}
          of={`/${pool?.all_cores ?? 0}`}
        >
          across the Pool
        </Stat>
        <Stat
          name="runs"
          title="Runs"
          icon={Zap}
          info={{
            id: "about-runs",
            text: "Runs that started in the period, against the same length of time just before it.",
          }}
          value={totals?.runs ?? "–"}
        >
          {totals && (
            <>
              <span
                className={cn(
                  "inline-flex items-center gap-1 [&>svg]:size-3.5",
                  totals.change > 0 && "text-ok",
                  totals.change < 0 && "text-warn",
                )}
              >
                {totals.change > 0 && <TrendingUp aria-hidden="true" />}
                {totals.change < 0 && <TrendingDown aria-hidden="true" />}
                {signed(totals.change)}
              </span>{" "}
              in the last {label}, against the {label} before
              {totals.kept_here > 0 && `; ${totals.kept_here} kept here`}
            </>
          )}
        </Stat>
        <Stat
          name="succeeded"
          title="Succeeded"
          icon={CircleCheck}
          info={{
            id: "about-succeeded",
            text: "The share of the period's Runs whose command exited with 0. A failed Run's command exited with another code; an ibx error is a Run that ibx couldn't finish.",
          }}
          value={totals?.runs ? totals.success_rate : "–"}
          of={totals?.runs ? "%" : undefined}
        >
          {totals &&
            (totals.failed || totals.broke ? (
              <>
                <span className="text-destructive">{totals.failed} failed</span>
                {totals.broke > 0 && (
                  <>
                    , <span className="text-warn">{totals.broke} ibx errors</span>
                  </>
                )}
              </>
            ) : (
              "No failures"
            ))}
          {totals?.lost ? `, ${totals.lost} lost` : ""}
        </Stat>
        <Stat
          name="median"
          title="Median Run"
          icon={Timer}
          info={{
            id: "about-median",
            text: "The middle of the period's Run durations, from start to end, time in the Queue included.",
          }}
          value={totals?.runs ? span(totals.median_ms) : "–"}
        >
          {totals?.runs ? `the slowest took ${span(totals.slowest_ms)}` : "No Runs yet"}
        </Stat>
        <Stat
          name="overhead"
          title="ibx overhead"
          icon={Gauge}
          info={{
            id: "about-overhead",
            text: "Connecting over SSH, sending files and bringing changed files back, as a share of the time of the Runs ibx timed.",
          }}
          value={totals?.timed ? totals.overhead_share : "–"}
          of={totals?.timed ? "%" : undefined}
        >
          {totals?.timed
            ? `${span(totals.overhead_each_ms)} a Run${totals.waited_ms > 0 ? `, ${span(totals.waited_ms)} queued in all` : ""}`
            : "No timed Runs yet"}
        </Stat>
      </ul>
    </section>
  )
}

function Fact({ term, children }: { term: string; children: ReactNode }) {
  return (
    <div className="grid gap-0.5">
      <dt className="text-xs text-muted-foreground">{term}</dt>
      <dd className="flex items-center gap-1.5 text-sm [&>svg]:size-3.5">{children}</dd>
    </div>
  )
}

function MachineCard({ m, share, label }: { m: Machine; share?: Share; label: string }) {
  const r = m.report
  return (
    <li data-machine={m.name} className={cn(card, "grid content-start gap-4")}>
      <div className="flex flex-wrap items-center gap-2">
        <span aria-hidden="true" className={`size-2.5 rounded-full ${dotTone[m.badge.tone]}`} />
        <h3 className="text-lg font-semibold [overflow-wrap:anywhere]">{m.name}</h3>
        {m.sender && (
          <span className="rounded-full border px-2 py-0.5 text-xs text-muted-foreground">
            this computer
          </span>
        )}
        <span
          className={cn(
            "ml-auto rounded-full border px-2 py-0.5 text-xs font-medium",
            badgeTone[m.badge.tone],
          )}
        >
          {m.badge.label}
        </span>
      </div>
      <p data-state>{m.state}</p>
      {r && (
        <div className="grid gap-3">
          <LabelledMeter
            label="Load"
            value={r.load_percent}
            high={r.load_percent >= 85}
            text={`${r.load.toFixed(1)} on ${r.cores} cores`}
          />
          <LabelledMeter
            label="Memory"
            value={r.memory_percent}
            high={r.memory_percent >= 85}
            text={`${size(r.memory_used)} of ${size(r.memory_total)} used`}
          />
          <LabelledMeter
            label="Runs"
            value={r.slots_percent}
            high={r.slots_percent >= 100}
            text={`${r.going} of ${r.slots}${r.run_limit ? " allowed" : " cores"}`}
          />
        </div>
      )}
      {m.load && (
        <p data-load className="text-sm text-muted-foreground">
          {m.load}
        </p>
      )}
      {r && (
        <dl className="grid grid-cols-2 gap-3">
          <Fact term="System">
            {r.os} {r.arch}
          </Fact>
          <Fact term="Power">
            {r.battery ? (
              r.plugged ? (
                <>
                  <BatteryCharging aria-hidden="true" />
                  plugged in
                </>
              ) : (
                <>
                  <BatteryMedium aria-hidden="true" />
                  on battery
                </>
              )
            ) : (
              <>
                <Plug aria-hidden="true" />
                no battery
              </>
            )}
          </Fact>
          <Fact term="In use">
            {r.in_use ? (
              <>
                <User aria-hidden="true" />
                someone is using it
              </>
            ) : (
              "idle"
            )}
          </Fact>
          <Fact term={`Runs, last ${label}`}>
            <span>
              {share?.runs ?? 0}
              {share?.failed ? (
                <span className="text-destructive">, {share.failed} failed</span>
              ) : (
                ""
              )}
            </span>
          </Fact>
          <Fact term="Median Run">{share?.runs ? span(share.median_ms) : "–"}</Fact>
        </dl>
      )}
      {r && (r.paused || r.rules.length > 0 || r.running.length > 0) && (
        <p className="flex flex-wrap gap-1.5 text-xs">
          {r.paused && (
            <span className="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-muted-foreground [&>svg]:size-3">
              <Pause aria-hidden="true" />
              Paused
            </span>
          )}
          {r.rules.map((rule) => (
            <span key={rule} className="rounded-full border px-2 py-0.5 font-mono">
              {rule}
            </span>
          ))}
          {r.running.map((program) => (
            <span
              key={program}
              className="inline-flex items-center gap-1 rounded-full border border-warn/40 px-2 py-0.5 text-warn [&>svg]:size-3"
            >
              <Monitor aria-hidden="true" />
              {program} is running
            </span>
          ))}
        </p>
      )}
      {m.current.length > 0 ? (
        <div className="grid gap-2">
          <h4 className="text-sm font-medium text-muted-foreground">Current Runs</h4>
          <ul className="grid gap-2">
            {m.current.map((c) => (
              <li
                key={c.run}
                data-run={c.run}
                className="grid gap-1 rounded-lg border px-3 py-2 [overflow-wrap:anywhere]"
              >
                <code data-command className="font-mono text-sm">
                  {c.command}
                </code>
                <p className="text-sm text-muted-foreground">
                  <a
                    id={`current-${c.run}`}
                    href={`/run?id=${c.run}`}
                    className="underline underline-offset-4"
                  >
                    Run {c.run}
                  </a>
                  {c.from && ` from ${c.from}`}
                  {c.setup_for && `, the Setup Script for ${c.setup_for}`}
                </p>
                {c.reason && (
                  <p data-reason className="text-sm">
                    Why here: {c.reason}
                  </p>
                )}
              </li>
            ))}
          </ul>
        </div>
      ) : (
        m.reached && <p className="text-sm text-muted-foreground">No Runs now.</p>
      )}
    </li>
  )
}

function Machines({ pool, stats }: { pool?: PoolData; stats?: Stats }) {
  return (
    <section id="machines" aria-labelledby="machines-heading">
      <SectionHead id="machines-heading" title="Machines">
        <a id="machine-settings" href="/machines" className={sectionLink}>
          Settings
        </a>
      </SectionHead>
      {pool?.machines.length === 0 && (
        <Empty>
          The Pool has no Machines. Add one on the{" "}
          <a id="add-machine" href="/machines" className="underline underline-offset-4">
            Machines page
          </a>
          , or with <code className="font-mono">ibx machine add NAME</code> in a terminal.
        </Empty>
      )}
      <ul className="grid gap-3 md:grid-cols-2 2xl:grid-cols-3">
        {pool?.machines.map((m) => (
          <MachineCard
            key={m.name}
            m={m}
            share={stats?.by_machine.find((s) => s.name === m.name)}
            label={stats?.period.label ?? ""}
          />
        ))}
      </ul>
    </section>
  )
}

const chartConfig = {
  succeeded: { label: "Succeeded", color: "var(--ok)" },
  failed: { label: "Failed", color: "var(--destructive)" },
} satisfies ChartConfig

function tick(start: string, period: string) {
  const t = new Date(start)
  if (period === "30d") {
    return t.toLocaleDateString("en-US", { month: "short", day: "numeric" })
  }
  const hour = `${String(t.getHours()).padStart(2, "0")}:00`
  if (period === "7d") {
    return `${t.toLocaleDateString("en-US", { weekday: "short" })} ${hour}`
  }
  return hour
}

function RunsChart({ stats }: { stats: Stats }) {
  const a = stats.activity
  const data = a.columns.map((c) => ({
    from: tick(c.start, stats.period.name),
    succeeded: c.succeeded,
    failed: c.failed,
  }))
  const ran = a.columns.filter((c) => c.succeeded + c.failed > 0)
  return (
    <section id="activity" aria-labelledby="activity-heading" className={cn(card, "lg:col-span-2")}>
      <SectionHead id="activity-heading" title={`Runs per ${a.every}`} />
      <p id="activity-summary" className="mb-3 text-sm text-muted-foreground">
        Since {when(a.since)}: {count(stats.totals.runs, "Run", "Runs")}, at most {a.busiest} per{" "}
        {a.every}.
      </p>
      <ChartContainer config={chartConfig} className="aspect-auto h-56 w-full">
        <BarChart data={data} margin={{ left: -20, right: 4 }}>
          <CartesianGrid vertical={false} />
          <XAxis dataKey="from" tickLine={false} axisLine={false} minTickGap={24} />
          <YAxis allowDecimals={false} tickLine={false} axisLine={false} width={44} />
          <ChartTooltip cursor={false} content={<ChartTooltipContent />} />
          <Bar
            dataKey="succeeded"
            stackId="runs"
            fill="var(--color-succeeded)"
            isAnimationActive={false}
          />
          <Bar
            dataKey="failed"
            stackId="runs"
            fill="var(--color-failed)"
            radius={[3, 3, 0, 0]}
            isAnimationActive={false}
          />
        </BarChart>
      </ChartContainer>
      <ul aria-hidden="true" className="mt-2 flex gap-4 text-sm text-muted-foreground">
        <li className="flex items-center gap-1.5">
          <span className="size-2.5 rounded-[2px] bg-ok" />
          Succeeded
        </li>
        <li className="flex items-center gap-1.5">
          <span className="size-2.5 rounded-[2px] bg-destructive" />
          Failed
        </li>
      </ul>
      {ran.length > 0 && (
        <table className="sr-only">
          <caption>Runs per {a.every}</caption>
          <thead>
            <tr>
              <th scope="col">From</th>
              <th scope="col">Succeeded</th>
              <th scope="col">Failed</th>
            </tr>
          </thead>
          <tbody>
            {ran.map((c) => (
              <tr key={c.start}>
                <th scope="row">{when(c.start)}</th>
                <td>{c.succeeded}</td>
                <td>{c.failed}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}

function Waiting({ pool }: { pool?: PoolData }) {
  return (
    <section id="queue" aria-labelledby="queue-heading" className={card}>
      <SectionHead id="queue-heading" title="Queue">
        <Link id="reorder-queue" to="/queue" className={sectionLink}>
          Reorder
        </Link>
      </SectionHead>
      {pool && pool.queue.length > 0 ? (
        <ol className="grid gap-3">
          {pool.queue.map((q) => (
            <li
              key={`${q.machine}-${q.run}`}
              data-queued={q.run}
              className="grid grid-cols-[auto_minmax(0,1fr)] gap-3 [overflow-wrap:anywhere]"
            >
              <span
                aria-hidden="true"
                className="flex size-7 items-center justify-center rounded-full bg-secondary text-sm tabular-nums"
              >
                {q.position}
              </span>
              <div className="grid gap-1">
                <code className="font-mono text-sm">{q.command}</code>
                <p className="text-sm text-muted-foreground">
                  Run {q.run}, number {q.position} for {q.machine}, from {q.from}, waiting since{" "}
                  {when(q.since)}
                </p>
                <p className="text-sm">Why it waits: {q.reason}</p>
              </div>
            </li>
          ))}
        </ol>
      ) : pool?.queue_error ? (
        <Empty>ibx can't tell what waits while a Machine doesn't answer.</Empty>
      ) : (
        <Empty>No Runs are waiting.</Empty>
      )}
    </section>
  )
}

function Recent({ stats }: { stats: Stats }) {
  return (
    <section id="recent" aria-labelledby="recent-heading" className={cn(card, "lg:col-span-2")}>
      <SectionHead id="recent-heading" title="Recent Runs">
        <a id="search-log" href="/runs" className={sectionLink}>
          Search the log
        </a>
      </SectionHead>
      {stats.recent.length > 0 ? (
        <>
          <PhaseLegend />
          <ul className="mt-2">
            {stats.recent.map((r) => (
              <LoggedRunRow key={`${r.run}-${r.start}`} run={r} />
            ))}
          </ul>
        </>
      ) : (
        <Empty>No Runs yet.</Empty>
      )}
    </section>
  )
}

function Failures({ stats, now }: { stats: Stats; now: number }) {
  return (
    <section id="failures" aria-labelledby="failures-heading" className={card}>
      <SectionHead id="failures-heading" title={`Failures, last ${stats.period.label}`}>
        <a id="all-failures" href="/runs?exit=failed" className={sectionLink}>
          All of them
        </a>
      </SectionHead>
      {stats.failures.length > 0 ? (
        <ul className="grid gap-3">
          {stats.failures.map((f) => {
            const command = <code className="font-mono text-sm">{f.command}</code>
            return (
              <li
                key={`${f.run}-${f.start}`}
                className="grid grid-cols-[auto_minmax(0,1fr)] gap-3 [overflow-wrap:anywhere]"
              >
                <span
                  aria-hidden="true"
                  className={`mt-1.5 size-2 rounded-full ${outcomeDot[f.outcome]}`}
                />
                <div className="grid gap-1">
                  <p>
                    {f.run ? (
                      <a
                        id={`failure-${f.run}-${Date.parse(f.start)}`}
                        href={`/run?id=${f.run}`}
                        className="hover:underline"
                      >
                        {command}
                      </a>
                    ) : (
                      command
                    )}
                  </p>
                  <p className="text-sm text-muted-foreground">
                    <span className={outcomeText[f.outcome]}>{exit(f.exit_code)}</span> on{" "}
                    {f.machine}, {ago(f.start, now)}
                  </p>
                  {f.error && <p className="text-sm text-destructive">ibx: {f.error}</p>}
                </div>
              </li>
            )
          })}
        </ul>
      ) : (
        <Empty>No failures.</Empty>
      )}
    </section>
  )
}

function Shares({
  id,
  title,
  shares,
  stats,
  now,
}: {
  id: string
  title: string
  shares: Share[]
  stats: Stats
  now: number
}) {
  return (
    <section id={id} aria-labelledby={`${id}-heading`} className={card}>
      <SectionHead id={`${id}-heading`} title={title} />
      {shares.length > 0 ? (
        <ul className="grid gap-4">
          {shares.map((s) => (
            <li key={s.name} className="grid gap-1">
              <LabelledMeter
                label={s.name}
                value={s.percent}
                text={`${count(s.runs, "Run", "Runs")} · ${s.percent}%`}
              />
              <p className="text-xs text-muted-foreground">
                {s.failed > 0 && <span className="text-destructive">{s.failed} failed · </span>}
                median {span(s.median_ms)} · last {ago(s.last, now)}
              </p>
            </li>
          ))}
        </ul>
      ) : (
        <Empty>No Runs in the last {stats.period.label}.</Empty>
      )}
    </section>
  )
}

function Commands({ stats, now }: { stats: Stats; now: number }) {
  return (
    <section id="commands" aria-labelledby="commands-heading" className={cn(card, "lg:col-span-2")}>
      <SectionHead id="commands-heading" title="Commands run most" />
      {stats.commands.length > 0 ? (
        <ol className="grid gap-3">
          {stats.commands.map((c) => (
            <li key={c.name} className="grid gap-2 border-b pb-3 last:border-0 last:pb-0">
              <code className="font-mono text-sm [overflow-wrap:anywhere]">{c.name}</code>
              <dl className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                <Fact term="Runs">{c.runs}</Fact>
                <Fact term="Failed">
                  {c.failed > 0 ? (
                    <span className="text-destructive">{c.failed_percent}%</span>
                  ) : (
                    "0%"
                  )}
                </Fact>
                <Fact term="Median">{span(c.median_ms)}</Fact>
                <Fact term="Last">{ago(c.last, now)}</Fact>
              </dl>
            </li>
          ))}
        </ol>
      ) : (
        <Empty>No Runs in the last {stats.period.label}.</Empty>
      )}
    </section>
  )
}

function Phases({ stats }: { stats: Stats }) {
  return (
    <section id="phases" aria-labelledby="phases-heading" className={card}>
      <SectionHead id="phases-heading" title="Where Run time goes">
        <InfoTip id="about-phases" name="Where Run time goes">
          The time of every timed Run in the period, split into the steps ibx takes.
        </InfoTip>
      </SectionHead>
      {stats.phases.length > 0 ? (
        <ul className="grid gap-4">
          {stats.phases.map((p) => (
            <li key={p.tone}>
              <LabelledMeter
                label={p.name}
                value={p.percent}
                text={`${span(p.took_ms)} · ${p.percent}%`}
                fill={phaseFill[p.tone]}
              />
            </li>
          ))}
        </ul>
      ) : (
        <Empty>No timed Runs in the last {stats.period.label}.</Empty>
      )}
    </section>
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
  const link = useLinkProps({ to: "/", search: first ? {} : { period: period.name } })
  return (
    <a
      {...link}
      aria-current={chosen ? "page" : undefined}
      data-chosen={chosen}
      className="rounded-md px-3 py-1.5 text-sm text-muted-foreground hover:text-foreground data-[chosen=true]:bg-accent data-[chosen=true]:font-medium data-[chosen=true]:text-foreground"
    >
      {period.label}
    </a>
  )
}

function Periods({ stats, chosen }: { stats?: Stats; chosen: string }) {
  return (
    <nav aria-label="Period" className="flex w-fit gap-1 rounded-lg border bg-card p-1">
      {stats?.periods.map((p, i) => (
        <PeriodChip key={p.name} period={p} first={i === 0} chosen={p.name === chosen} />
      ))}
    </nav>
  )
}

export function Pool() {
  const { period } = route.useSearch()
  const pool = useLive<PoolData>("/api/pool")
  const statsLive = useLive<Stats>(`/api/stats?${new URLSearchParams(period ? { period } : {})}`)
  const now = useNow()
  const known = statsLive.data?.periods.some((p) => p.name === period)
  const stats =
    statsLive.data && (!known || statsLive.data.period.name === period) ? statsLive.data : undefined
  const p = pool.data
  return (
    <div className="grid gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <LiveState connection={pool.connection} />
        <Periods stats={statsLive.data} chosen={stats?.period.name ?? ""} />
      </div>
      {pool.problem && <p role="alert">ibx couldn't read the Pool: {pool.problem}</p>}
      {statsLive.problem && <p role="alert">ibx couldn't read the Run log: {statsLive.problem}</p>}
      {p && <Attention pool={p} />}
      <Figures pool={p} stats={stats} now={now} />
      <Machines pool={p} stats={stats} />
      <div className="grid gap-5 lg:grid-cols-3">
        {stats && <RunsChart stats={stats} />}
        <Waiting pool={p} />
        {stats && (
          <>
            <Recent stats={stats} />
            <Failures stats={stats} now={now} />
            <Shares
              id="by-machine"
              title="By Machine"
              shares={stats.by_machine}
              stats={stats}
              now={now}
            />
            <Shares
              id="by-project"
              title="By Project"
              shares={stats.by_project}
              stats={stats}
              now={now}
            />
            <Shares
              id="by-agent"
              title="By agent"
              shares={stats.by_agent}
              stats={stats}
              now={now}
            />
            <Commands stats={stats} now={now} />
            <Phases stats={stats} />
          </>
        )}
      </div>
    </div>
  )
}
