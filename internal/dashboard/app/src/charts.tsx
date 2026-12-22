import { Fragment, type ReactNode } from "react"
import {
  Bar,
  BarChart,
  CartesianGrid,
  ReferenceLine,
  Scatter,
  ScatterChart,
  XAxis,
  YAxis,
  ZAxis,
} from "recharts"
import type { Activity, Band, LoggedRun, PastRun, Share } from "./api.gen"
import { type ChartConfig, ChartContainer, ChartTooltip, ChartTooltipContent } from "./chart"
import { cn } from "./cn"
import { clock, count, date, roughly, span, when } from "./format"

const hour = 3_600_000
const minute = 60_000

export type Series = { key: string; label: string; colour: string }

type Mark = "square" | "circle" | "cross" | "triangle" | "dashes" | "range"

const drawn: Record<Mark, string> = {
  square: "M0.5 0.5h9v9h-9z",
  circle: "M5 1a4 4 0 1 1 0 8a4 4 0 1 1 0-8z",
  cross: "M3.4 0h3.2v3.4H10v3.2H6.6V10H3.4V6.6H0V3.4h3.4z",
  triangle: "M5 0.5L10 9.5H0z",
  dashes: "M0 4h4v2H0zM6 4h4v2H6z",
  range: "M3 0h4v10H3z",
}

export function Key({ mark = "square", colour }: { mark?: Mark; colour: string }) {
  return (
    <svg aria-hidden="true" viewBox="0 0 10 10" className="size-2.5" fill={colour}>
      <path d={drawn[mark]} />
    </svg>
  )
}

type LegendItem = { label: string; colour: string; mark?: Mark }

export function Legend({ items }: { items: readonly LegendItem[] }) {
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs">
      {items.map((s) => (
        <li key={s.label} className="flex items-center gap-1.5 text-muted-foreground">
          <Key mark={s.mark} colour={s.colour} />
          {s.label}
        </li>
      ))}
    </ul>
  )
}

function configOf(series: Series[]): ChartConfig {
  return Object.fromEntries(series.map((s) => [s.key, { label: s.label, color: s.colour }]))
}

function tick(start: string, period: string) {
  if (period === "30d") {
    return date(start)
  }
  if (period === "7d") {
    const weekday = new Date(start).toLocaleDateString("en-GB", { weekday: "short" })
    return `${weekday} ${clock(start)}`
  }
  return `${clock(start).slice(0, 3)}00`
}

export function HiddenTable({
  caption,
  head,
  rows,
}: {
  caption: string
  head: string[]
  rows: { key: string; cells: ReactNode[] }[]
}) {
  return (
    <div className="sr-only">
      <table>
        <caption>{caption}</caption>
        <thead>
          <tr>
            {head.map((h) => (
              <th key={h} scope="col">
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.key}>
              {r.cells.map((c, i) =>
                i === 0 ? (
                  <th key={head[i]} scope="row">
                    {c}
                  </th>
                ) : (
                  <td key={head[i]}>{c}</td>
                ),
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

const countSteps = [1, 2, 5, 10, 20, 25, 50, 100, 200, 250, 500, 1000]
const minuteSteps = [1, 2, 5, 10, 15, 20, 30, 60, 120, 180, 240, 360, 720]

function scaled(values: number[], steps: number[]) {
  const most = Math.max(0, ...values)
  const step = steps.find((s) => most / s <= 4) ?? Math.ceil(most / 4)
  const ticks = Array.from({ length: Math.max(1, Math.ceil(most / step)) + 1 }, (_, i) => i * step)
  return { ticks, domain: [0, ticks.at(-1) ?? 1] }
}

const plot = "aspect-auto h-52 w-full"
const tip = "grid gap-0.5 rounded-lg border bg-popover px-2.5 py-1.5 text-xs shadow-xl"
const margin = { left: 0, right: 4, top: 6, bottom: 0 }

export const outcomes: Series[] = [
  { key: "failed", label: "Failed", colour: "var(--destructive)" },
  { key: "succeeded", label: "Succeeded", colour: "var(--data)" },
]

export function RunsPerBucket({ activity, period }: { activity: Activity; period: string }) {
  const data = activity.columns.map((c) => ({
    from: tick(c.start, period),
    succeeded: c.succeeded,
    failed: c.failed,
  }))
  const ran = activity.columns.filter((c) => c.succeeded + c.failed > 0)
  return (
    <>
      <ChartContainer config={configOf(outcomes)} className={plot}>
        <BarChart data={data} margin={margin} barCategoryGap="18%">
          <CartesianGrid vertical={false} />
          <XAxis height={22} dataKey="from" tickLine={false} axisLine={false} minTickGap={32} />
          <YAxis
            {...scaled(
              data.map((d) => d.succeeded + d.failed),
              countSteps,
            )}
            tickLine={false}
            axisLine={false}
            width={48}
          />
          <ChartTooltip cursor={{ fill: "var(--accent)" }} content={<ChartTooltipContent />} />
          {outcomes.map((s) => (
            <Bar
              key={s.key}
              dataKey={s.key}
              stackId="runs"
              fill={s.colour}
              stroke="var(--card)"
              isAnimationActive={false}
            />
          ))}
        </BarChart>
      </ChartContainer>
      <HiddenTable
        caption={`Runs per ${activity.every}`}
        head={["From", "Succeeded", "Failed"]}
        rows={ran.map((c) => ({
          key: c.start,
          cells: [when(c.start), c.succeeded, c.failed],
        }))}
      />
    </>
  )
}

export function MachineTime({
  activity,
  period,
  machines,
}: {
  activity: Activity
  period: string
  machines: Share[]
}) {
  const { columns, every } = activity
  const most = Math.max(1, ...columns.flatMap((c) => machines.map((m) => c.busy_ms[m.name] ?? 0)))
  const marks = [0, Math.floor(columns.length / 2), columns.length - 1]
  return (
    <div className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-end gap-x-4 gap-y-3">
      {machines.map((m) => (
        <Fragment key={m.name}>
          <div className="grid gap-0.5 self-center">
            <span className="font-medium">{m.name}</span>
            <span className="text-xs text-muted-foreground tabular-nums">
              {count(m.runs, "Run", "Runs")}
              {m.failed > 0 && `, ${m.failed} failed`}
            </span>
          </div>
          <svg
            role="img"
            aria-label={`${m.name} worked ${span(m.spent_ms)}`}
            viewBox={`0 0 ${columns.length} 1`}
            preserveAspectRatio="none"
            className="h-9 w-full border-b"
          >
            {columns.map((c, i) => {
              const ms = c.busy_ms[m.name] ?? 0
              const height = ms > 0 ? Math.max(0.05, ms / most) : 0
              return (
                <rect
                  key={c.start}
                  x={i + 0.12}
                  y={1 - height}
                  width={0.76}
                  height={height}
                  fill="var(--data)"
                >
                  <title>{`${tick(c.start, period)}: ${span(ms)}`}</title>
                </rect>
              )
            })}
          </svg>
          <span className="self-center text-right tabular-nums">{span(m.spent_ms)}</span>
        </Fragment>
      ))}
      <div
        aria-hidden="true"
        className="col-start-2 -mt-2 flex justify-between text-xs text-muted-foreground"
      >
        {marks.map((i) => (
          <span key={i}>{columns[i] && tick(columns[i].start, period)}</span>
        ))}
      </div>
      <p className="col-span-3 text-xs text-muted-foreground">
        One scale for all: the tallest bar is {span(most)} in{" "}
        {{ hour: "an hour", day: "a day" }[every] ?? every}.
      </p>
      <div className="col-span-3 contents">
        <HiddenTable
          caption={`Machine time per ${every}`}
          head={["From", ...machines.map((m) => m.name)]}
          rows={columns
            .filter((c) => Object.keys(c.busy_ms).length > 0)
            .map((c) => ({
              key: c.start,
              cells: [when(c.start), ...machines.map((m) => span(c.busy_ms[m.name] ?? 0))],
            }))}
        />
      </div>
    </div>
  )
}

export const durations: LegendItem[] = [
  { label: "Median", colour: "var(--data-strong)", mark: "circle" },
  { label: "Up to the slowest 5%", colour: "var(--data-soft)", mark: "range" },
]

type Range = { from: string; median: number; p95: number; runs: number; took: number[] | null }

function RangeMark(props: unknown) {
  const { x, y, width, height, payload } = props as {
    x: number
    y: number
    width: number
    height: number
    payload: Range
  }
  if (!payload.took) {
    return <g />
  }
  const middle = x + width / 2
  const wide = Math.min(8, width)
  const top = Math.min(y, y + height)
  const tall = Math.abs(height)
  return (
    <g>
      <rect
        x={middle - wide / 2}
        y={top}
        width={wide}
        height={tall}
        rx={wide / 2}
        fill="var(--data-soft)"
      />
      <circle cx={middle} cy={top + tall} r={3.5} fill="var(--data-strong)" />
    </g>
  )
}

export function DurationRange({ activity, period }: { activity: Activity; period: string }) {
  const ran = activity.columns.filter((c) => c.succeeded + c.failed > 0)
  const data: Range[] = activity.columns.map((c) => {
    const runs = c.succeeded + c.failed
    const median = c.median_ms / minute
    const p95 = c.p95_ms / minute
    return { from: tick(c.start, period), median, p95, runs, took: runs > 0 ? [median, p95] : null }
  })
  return (
    <>
      <ChartContainer config={{}} className={plot}>
        <BarChart data={data} margin={margin}>
          <CartesianGrid vertical={false} />
          <XAxis height={22} dataKey="from" tickLine={false} axisLine={false} minTickGap={32} />
          <YAxis
            {...scaled(
              data.map((d) => (d.took ? d.p95 : 0)),
              minuteSteps,
            )}
            tickLine={false}
            axisLine={false}
            width={48}
            tickFormatter={(v) => `${v} min`}
          />
          <ChartTooltip
            cursor={{ fill: "var(--accent)" }}
            content={({ payload }) => {
              const d = payload?.[0]?.payload as Range | undefined
              return d?.took ? (
                <div className={tip}>
                  <span className="font-medium">
                    {d.from}, {count(d.runs, "Run", "Runs")}
                  </span>
                  <span className="text-muted-foreground">median {span(d.median * minute)}</span>
                  <span className="text-muted-foreground">95% within {span(d.p95 * minute)}</span>
                </div>
              ) : null
            }}
          />
          <Bar dataKey="took" shape={RangeMark} isAnimationActive={false} />
        </BarChart>
      </ChartContainer>
      <HiddenTable
        caption={`How long Runs took per ${activity.every}`}
        head={["From", "Median", "95% took at most"]}
        rows={ran.map((c) => ({
          key: c.start,
          cells: [when(c.start), span(c.median_ms), span(c.p95_ms)],
        }))}
      />
    </>
  )
}

export function Lengths({ bands }: { bands: Band[] }) {
  return (
    <>
      <ChartContainer config={configOf(outcomes)} className={plot}>
        <BarChart data={bands} margin={margin} barCategoryGap="4%">
          <CartesianGrid vertical={false} />
          <XAxis
            height={24}
            dataKey="label"
            tickLine={false}
            axisLine={false}
            interval={0}
            tickMargin={6}
          />
          <YAxis
            {...scaled(
              bands.map((b) => b.succeeded + b.failed),
              countSteps,
            )}
            tickLine={false}
            axisLine={false}
            width={48}
          />
          <ChartTooltip cursor={{ fill: "var(--accent)" }} content={<ChartTooltipContent />} />
          {outcomes.map((s) => (
            <Bar
              key={s.key}
              dataKey={s.key}
              stackId="runs"
              fill={s.colour}
              stroke="var(--card)"
              isAnimationActive={false}
            />
          ))}
        </BarChart>
      </ChartContainer>
      <HiddenTable
        caption="Runs by how long they took"
        head={["Took", "Succeeded", "Failed"]}
        rows={bands.map((b) => ({ key: b.label, cells: [b.label, b.succeeded, b.failed] }))}
      />
    </>
  )
}

export function ShareBar({
  part,
  failed = 0,
  most,
  className,
}: {
  part: number
  failed?: number
  most: number
  className?: string
}) {
  return (
    <span aria-hidden="true" className={cn("flex h-1.5 gap-px", className)}>
      {failed > 0 && (
        <span
          className="min-w-0.5 rounded-[1px] bg-destructive"
          style={{ width: `${(failed / most) * 100}%` }}
        />
      )}
      {part > failed && (
        <span
          className="min-w-0.5 rounded-[1px] bg-data"
          style={{ width: `${((part - failed) / most) * 100}%` }}
        />
      )}
    </span>
  )
}

type Dot = { at: number; took: number; run: string; title: string; outcome: string }

const marks = [
  { outcome: "ok", label: "Succeeded", colour: "var(--data)", mark: "circle" },
  { outcome: "failed", label: "Failed", colour: "var(--destructive)", mark: "cross" },
  { outcome: "broke", label: "Lost or ibx error", colour: "var(--warn)", mark: "triangle" },
] as const

export function markLegend(runs: LoggedRun[]): LegendItem[] {
  return marks.filter((m) => runs.some((r) => r.outcome === m.outcome))
}

function DotTip({ payload }: { payload?: readonly { payload?: Dot }[] }) {
  const dot = payload?.[0]?.payload
  if (!dot) {
    return null
  }
  return (
    <div className={cn(tip, "max-w-80")}>
      <code className="line-clamp-2 font-mono">{dot.title}</code>
      <span className="text-muted-foreground">
        {when(dot.at)}, took {span(dot.took)}
      </span>
    </div>
  )
}

const ticks = [1000, 10_000, minute, 10 * minute, hour, 10 * hour]

const hourSteps = [1, 2, 3, 6, 12]

function timeTicks(from: number, to: number, oneDay: boolean) {
  const most = 5
  const length = to - from
  const step = oneDay
    ? (hourSteps.find((h) => length / (h * hour) <= most) ?? 12)
    : Math.ceil(length / (24 * hour) / most)
  const at = (i: number) => {
    const t = new Date(from)
    t.setHours(oneDay ? i * step : 0, 0, 0, 0)
    if (!oneDay) {
      t.setDate(t.getDate() + 1 + i * step)
    }
    return t.getTime()
  }
  const found: number[] = []
  for (let i = 0; at(i) <= to; i++) {
    if (at(i) >= from) {
      found.push(at(i))
    }
  }
  return found
}

export function RunDots({ runs, open }: { runs: LoggedRun[]; open: (run: string) => void }) {
  const dots = runs
    .filter((r) => r.took_ms > 0)
    .map((r) => ({
      at: Date.parse(r.start),
      took: r.took_ms,
      run: r.run,
      title: r.title,
      outcome: r.outcome,
    }))
  const starts = dots.map((d) => d.at)
  const first = Math.min(...starts)
  const last = Math.max(...starts)
  const oneDay = last - first < 36 * hour
  const longest = Math.max(...dots.map((d) => d.took))
  const shortest = Math.min(...dots.map((d) => d.took))
  const above = ticks.find((t) => t >= longest) ?? longest
  const below = ticks.findLast((t) => t <= shortest) ?? 100
  return (
    <div
      role="img"
      aria-label={`${dots.length} Runs by when they started and how long they took, from ${span(shortest)} to ${span(longest)}. The list below has each of them.`}
    >
      <ChartContainer config={{}} className="aspect-auto h-28 w-full max-sm:h-40">
        <ScatterChart margin={{ left: 0, right: 16, top: 8, bottom: 0 }} accessibilityLayer={false}>
          <CartesianGrid vertical={false} />
          <XAxis
            height={26}
            tickMargin={8}
            type="number"
            dataKey="at"
            domain={[first, last]}
            ticks={timeTicks(first, last, oneDay)}
            interval={0}
            tickLine={false}
            axisLine={false}
            tickFormatter={(t: number) => (oneDay ? clock(t) : date(t))}
          />
          <YAxis
            type="number"
            dataKey="took"
            scale="log"
            domain={[below, above]}
            ticks={ticks.filter((t) => t >= below && t <= above)}
            tickLine={false}
            axisLine={false}
            width={52}
            tickFormatter={(t: number) => roughly(t).replace(".0", "")}
          />
          <ZAxis range={[28, 28]} />
          <ChartTooltip cursor={false} content={<DotTip />} />
          {marks.map((m) => (
            <Scatter
              key={m.outcome}
              data={dots.filter((d) => d.outcome === m.outcome)}
              fill={m.colour}
              fillOpacity={0.85}
              shape={m.mark}
              isAnimationActive={false}
              className="cursor-pointer"
              onClick={(dot) => {
                const { run } = dot.payload as Dot
                if (run) {
                  open(run)
                }
              }}
            />
          ))}
        </ScatterChart>
      </ChartContainer>
    </div>
  )
}

const pastMarks: (LegendItem & { outcome: string; said: string })[] = [
  { outcome: "ok", label: "Succeeded", colour: "var(--data)", said: "succeeded" },
  {
    outcome: "failed",
    label: "Failed",
    colour: "var(--destructive)",
    mark: "cross",
    said: "failed",
  },
  {
    outcome: "broke",
    label: "Lost or ibx error",
    colour: "var(--warn)",
    mark: "triangle",
    said: "lost or stopped by an ibx error",
  },
]

function pastMark(p: PastRun) {
  return pastMarks.find((m) => m.outcome === p.outcome)
}

export function usual(past: PastRun[]) {
  return past.toSorted((a, b) => a.took_ms - b.took_ms)[Math.floor(past.length / 2)]?.took_ms ?? 0
}

export function pastLegend(past: PastRun[]): LegendItem[] {
  return pastMarks.filter((m) => past.some((p) => p.outcome === m.outcome))
}

export function PastRuns({ past, shown }: { past: PastRun[]; shown: string }) {
  const data = past.map((p) => ({ ...p, took: p.took_ms / minute }))
  return (
    <div
      role="img"
      aria-label={`The last ${past.length} Runs of this command: ${past.map((p) => `${span(p.took_ms)} ${pastMark(p)?.said ?? p.outcome}`).join(", ")}`}
    >
      <ChartContainer config={{}} className="aspect-auto h-32 w-full">
        <BarChart
          data={data}
          margin={{ left: 0, right: 4, top: 14, bottom: 0 }}
          barCategoryGap="16%"
          accessibilityLayer={false}
        >
          <YAxis
            tickLine={false}
            axisLine={false}
            width={48}
            tickCount={3}
            tickFormatter={(v: number) => roughly(v * minute)}
          />
          <ChartTooltip
            cursor={{ fill: "var(--accent)" }}
            content={({ payload }) => {
              const p = payload?.[0]?.payload as PastRun | undefined
              return p ? (
                <div className={tip}>
                  <span className="font-medium">
                    {span(p.took_ms)} on {p.machine}
                  </span>
                  <span className="text-muted-foreground">{when(p.start)}</span>
                </div>
              ) : null
            }}
          />
          <Bar
            dataKey="took"
            isAnimationActive={false}
            maxBarSize={28}
            shape={(props: unknown) => {
              const { x, y, width, height, payload } = props as {
                x: number
                y: number
                width: number
                height: number
                payload: PastRun
              }
              const mark = pastMark(payload)
              const colour = mark?.colour ?? "var(--muted-foreground)"
              const wide = Math.min(8, width)
              return (
                <g>
                  <rect
                    x={x}
                    y={y}
                    width={width}
                    height={Math.max(1, height)}
                    rx={1}
                    fill={colour}
                    stroke={payload.run === shown ? "var(--foreground)" : "none"}
                    strokeWidth={1.5}
                  />
                  {mark?.mark && (
                    <path
                      d={drawn[mark.mark]}
                      fill={colour}
                      transform={`translate(${x + (width - wide) / 2} ${y - wide - 3}) scale(${wide / 10})`}
                    />
                  )}
                </g>
              )
            }}
          />
          <ReferenceLine
            y={usual(past) / minute}
            stroke="var(--foreground)"
            strokeOpacity={0.7}
            strokeDasharray="4 4"
          />
        </BarChart>
      </ChartContainer>
    </div>
  )
}
