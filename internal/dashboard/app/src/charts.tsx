import type { ReactNode } from "react"
import {
  Bar,
  BarChart,
  CartesianGrid,
  Line,
  LineChart,
  ReferenceLine,
  Scatter,
  ScatterChart,
  XAxis,
  YAxis,
  ZAxis,
} from "recharts"
import type { Activity, Band, LoggedRun, PastRun } from "./api.gen"
import { type ChartConfig, ChartContainer, ChartTooltip, ChartTooltipContent } from "./chart"
import { cn } from "./cn"
import { clock, date, roughly, span, when } from "./format"
import { useMachineColour } from "./pool-context"

const hour = 3_600_000
const minute = 60_000

export type Series = { key: string; label: string; colour: string; mark?: Mark }

type Mark = "square" | "hatched" | "striped" | "circle" | "cross" | "triangle" | "line" | "dashes"

const drawn: Partial<Record<Mark, string>> = {
  circle: "M5 0.5a4.5 4.5 0 1 1 0 9a4.5 4.5 0 1 1 0-9z",
  cross: "M3.4 0h3.2v3.4H10v3.2H6.6V10H3.4V6.6H0V3.4h3.4z",
  triangle: "M5 0.5L10 9.5H0z",
  line: "M0 4h10v2H0z",
  dashes: "M0 4h4v2H0zM6 4h4v2H6z",
}

export function Key({ mark = "square", colour }: { mark?: Mark; colour: string }) {
  const path = drawn[mark]
  return path ? (
    <svg aria-hidden="true" viewBox="0 0 10 10" className="size-2.5" fill={colour}>
      <path d={path} />
    </svg>
  ) : (
    <span
      aria-hidden="true"
      className={cn(
        "block size-2.5 rounded-[3px]",
        mark === "hatched" && "bg-failed",
        mark === "striped" && "bg-broke",
      )}
      style={mark === "square" ? { background: colour } : undefined}
    />
  )
}

function Hatching() {
  return (
    <defs>
      <pattern
        id="failed"
        width="5"
        height="5"
        patternUnits="userSpaceOnUse"
        patternTransform="rotate(45)"
      >
        <rect width="5" height="5" fill="var(--destructive)" fillOpacity="0.4" />
        <rect width="3" height="5" fill="var(--destructive)" />
      </pattern>
      <pattern id="broke" width="4" height="4" patternUnits="userSpaceOnUse">
        <rect width="4" height="4" fill="var(--warn)" fillOpacity="0.4" />
        <rect width="2" height="4" fill="var(--warn)" />
      </pattern>
    </defs>
  )
}

function fillOf(s: Series) {
  return s.mark === "hatched" ? "url(#failed)" : `var(--color-${s.key})`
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
const hourSteps = [1, 2, 3, 5, 6, 10, 12, 20, 24, 50, 100]

function scaled(values: number[], steps: number[]) {
  const most = Math.max(0, ...values)
  const step = steps.find((s) => most / s <= 4) ?? Math.ceil(most / 4)
  const ticks = Array.from({ length: Math.max(1, Math.ceil(most / step)) + 1 }, (_, i) => i * step)
  return { ticks, domain: [0, ticks.at(-1) ?? 1] }
}

const plot = "aspect-auto h-52 w-full"
const margin = { left: 0, right: 4, top: 6, bottom: 0 }

export const outcomes: Series[] = [
  { key: "succeeded", label: "Succeeded", colour: "var(--ok)" },
  { key: "failed", label: "Failed", colour: "var(--destructive)", mark: "hatched" },
]

function spanTip(series: Series[], unit: number) {
  return (value: unknown, name: unknown) => {
    const s = series.find((each) => each.key === name)
    return (
      <>
        <span
          className="size-2.5 shrink-0 rounded-[2px]"
          style={{ background: s?.colour ?? "var(--muted-foreground)" }}
        />
        <span className="text-muted-foreground">{s?.label}</span>
        <span className="ml-auto pl-3 font-medium tabular-nums">{span(Number(value) * unit)}</span>
      </>
    )
  }
}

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
          <Hatching />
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
          <ChartTooltip
            cursor={{ fill: "var(--accent)", opacity: 0.6 }}
            content={<ChartTooltipContent />}
          />
          {outcomes.map((s) => (
            <Bar
              key={s.key}
              dataKey={s.key}
              stackId="runs"
              fill={fillOf(s)}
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
  machines: string[]
}) {
  const colour = useMachineColour()
  const series = machines.map((m, i) => ({ key: `m${i}`, label: m, colour: colour(m) }))
  const most = Math.max(
    0,
    ...activity.columns.map((c) => Object.values(c.busy_ms).reduce((sum, ms) => sum + ms, 0)),
  )
  const unit = most < 3 * hour ? minute : hour
  const data = activity.columns.map((c) => ({
    from: tick(c.start, period),
    ...Object.fromEntries(machines.map((m, i) => [`m${i}`, (c.busy_ms[m] ?? 0) / unit])),
  }))
  return (
    <>
      <ChartContainer config={configOf(series)} className={plot}>
        <BarChart data={data} margin={margin} barCategoryGap="18%">
          <CartesianGrid vertical={false} />
          <XAxis height={22} dataKey="from" tickLine={false} axisLine={false} minTickGap={32} />
          <YAxis
            {...scaled([most / unit], unit === hour ? hourSteps : minuteSteps)}
            tickLine={false}
            axisLine={false}
            width={48}
            tickFormatter={(v) => `${v} ${unit === hour ? "h" : "min"}`}
          />
          <ChartTooltip
            cursor={{ fill: "var(--accent)", opacity: 0.6 }}
            content={<ChartTooltipContent formatter={spanTip(series, unit)} />}
          />
          {series.map((s) => (
            <Bar
              key={s.key}
              dataKey={s.key}
              stackId="machines"
              fill={`var(--color-${s.key})`}
              isAnimationActive={false}
            />
          ))}
        </BarChart>
      </ChartContainer>
      <HiddenTable
        caption={`Machine time per ${activity.every}`}
        head={["From", ...machines]}
        rows={activity.columns
          .filter((c) => Object.keys(c.busy_ms).length > 0)
          .map((c) => ({
            key: c.start,
            cells: [when(c.start), ...machines.map((m) => span(c.busy_ms[m] ?? 0))],
          }))}
      />
    </>
  )
}

export const trend: Series[] = [
  { key: "median", label: "Median", colour: "var(--phase-command)", mark: "line" },
  {
    key: "p95",
    label: "Slowest 5% take longer than",
    colour: "var(--phase-return)",
    mark: "dashes",
  },
]

export function DurationTrend({ activity, period }: { activity: Activity; period: string }) {
  const ran = activity.columns.filter((c) => c.succeeded + c.failed > 0)
  const data = activity.columns.map((c) => {
    const any = c.succeeded + c.failed > 0
    return {
      from: tick(c.start, period),
      median: any ? c.median_ms / minute : null,
      p95: any ? c.p95_ms / minute : null,
    }
  })
  return (
    <>
      <ChartContainer config={configOf(trend)} className={plot}>
        <LineChart data={data} margin={margin}>
          <CartesianGrid vertical={false} />
          <XAxis height={22} dataKey="from" tickLine={false} axisLine={false} minTickGap={32} />
          <YAxis
            {...scaled(
              data.map((d) => d.p95 ?? 0),
              minuteSteps,
            )}
            tickLine={false}
            axisLine={false}
            width={48}
            tickFormatter={(v) => `${v} min`}
          />
          <ChartTooltip
            cursor={{ stroke: "var(--border)" }}
            content={<ChartTooltipContent formatter={spanTip(trend, minute)} />}
          />
          {trend.map((s) => (
            <Line
              key={s.key}
              dataKey={s.key}
              type="monotone"
              stroke={`var(--color-${s.key})`}
              strokeWidth={2}
              strokeDasharray={s.key === "p95" ? "5 4" : undefined}
              dot={{ r: 2, fill: `var(--color-${s.key})`, strokeWidth: 0 }}
              connectNulls
              isAnimationActive={false}
            />
          ))}
        </LineChart>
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
        <BarChart data={bands} margin={margin} barCategoryGap="14%">
          <Hatching />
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
          <ChartTooltip
            cursor={{ fill: "var(--accent)", opacity: 0.6 }}
            content={<ChartTooltipContent />}
          />
          {outcomes.map((s) => (
            <Bar
              key={s.key}
              dataKey={s.key}
              stackId="runs"
              fill={fillOf(s)}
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

export function SparkBars({
  values,
  colour,
  className,
}: {
  values: number[]
  colour: string
  className?: string
}) {
  const most = Math.max(...values, 0)
  const bars = (wanted: (v: number) => boolean) =>
    values
      .map((v, i) => {
        const height = v > 0 ? Math.max(0.06, v / most) : 0.03
        return wanted(v) ? `M${i + 0.12} 1v${-height}h0.76v${height}z` : ""
      })
      .join("")
  return (
    <svg
      aria-hidden="true"
      viewBox={`0 0 ${Math.max(1, values.length)} 1`}
      preserveAspectRatio="none"
      className={cn("h-8 w-full", className)}
    >
      <path d={bars((v) => v <= 0)} fill="var(--secondary)" />
      <path d={bars((v) => v > 0)} fill={colour} />
    </svg>
  )
}

export function Shareline({
  parts,
  label,
  className,
}: {
  parts: { key: string; share: number; colour: string }[]
  label: string
  className?: string
}) {
  return (
    <div
      role="img"
      aria-label={label}
      className={cn("flex h-3 w-full gap-px overflow-hidden rounded-full", className)}
    >
      {parts
        .filter((p) => p.share > 0)
        .map((p) => (
          <span
            key={p.key}
            className="min-w-px"
            style={{ flex: `${p.share} 1 0`, background: p.colour }}
          />
        ))}
    </div>
  )
}

type Dot = { at: number; took: number; run: string; title: string; outcome: string }

const marks = [
  { outcome: "ok", label: "Succeeded", colour: "var(--ok)", mark: "circle" },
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
    <div className="grid max-w-80 gap-1 rounded-lg border bg-popover px-2.5 py-1.5 text-xs shadow-xl">
      <code className="line-clamp-2 font-mono">{dot.title}</code>
      <span className="text-muted-foreground">
        {when(dot.at)}, took {span(dot.took)}
      </span>
    </div>
  )
}

const ticks = [1000, 10_000, minute, 10 * minute, hour, 10 * hour]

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
  const oneDay = Math.max(...starts) - Math.min(...starts) < 36 * hour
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
        <ScatterChart margin={{ left: 0, right: 8, top: 8, bottom: 0 }} accessibilityLayer={false}>
          <CartesianGrid vertical={false} />
          <XAxis
            height={22}
            type="number"
            dataKey="at"
            domain={["dataMin", "dataMax"]}
            tickLine={false}
            axisLine={false}
            minTickGap={48}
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
          <ZAxis range={[36, 36]} />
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

const pastMarks: (LegendItem & { outcome: string; fill: string; said: string })[] = [
  { outcome: "ok", label: "Succeeded", colour: "var(--ok)", fill: "var(--ok)", said: "succeeded" },
  {
    outcome: "failed",
    label: "Failed",
    colour: "var(--destructive)",
    mark: "hatched",
    fill: "url(#failed)",
    said: "failed",
  },
  {
    outcome: "broke",
    label: "Lost or ibx error",
    colour: "var(--warn)",
    mark: "striped",
    fill: "url(#broke)",
    said: "lost or stopped by an ibx error",
  },
]

function pastMark(p: PastRun) {
  return pastMarks.find((m) => m.outcome === p.outcome)
}

export function pastLegend(past: PastRun[]): LegendItem[] {
  return [
    ...pastMarks.filter((m) => past.some((p) => p.outcome === m.outcome)),
    { label: "Median", colour: "var(--muted-foreground)", mark: "dashes" },
  ]
}

export function PastRuns({ past, shown }: { past: PastRun[]; shown: string }) {
  const data = past.map((p) => ({ ...p, took: p.took_ms / minute }))
  const usual = [...past].sort((a, b) => a.took_ms - b.took_ms)[Math.floor(past.length / 2)]
  return (
    <div
      role="img"
      aria-label={`The last ${past.length} Runs of this command: ${past.map((p) => `${span(p.took_ms)} ${pastMark(p)?.said ?? p.outcome}`).join(", ")}`}
    >
      <ChartContainer config={{}} className="aspect-auto h-32 w-full">
        <BarChart
          data={data}
          margin={{ left: 0, right: 4, top: 6, bottom: 0 }}
          barCategoryGap="16%"
          accessibilityLayer={false}
        >
          <Hatching />
          <YAxis
            tickLine={false}
            axisLine={false}
            width={48}
            tickCount={3}
            tickFormatter={(v: number) => roughly(v * minute)}
          />
          <ChartTooltip
            cursor={{ fill: "var(--accent)", opacity: 0.6 }}
            content={({ payload }) => {
              const p = payload?.[0]?.payload as PastRun | undefined
              return p ? (
                <div className="grid gap-0.5 rounded-lg border bg-popover px-2.5 py-1.5 text-xs shadow-xl">
                  <span className="font-medium">
                    {span(p.took_ms)} on {p.machine}
                  </span>
                  <span className="text-muted-foreground">{when(p.start)}</span>
                </div>
              ) : null
            }}
          />
          {usual && (
            <ReferenceLine
              y={usual.took_ms / minute}
              stroke="var(--muted-foreground)"
              strokeDasharray="4 4"
            />
          )}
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
              const colour = pastMark(payload)?.fill ?? "var(--muted-foreground)"
              const here = payload.run === shown
              return (
                <rect
                  x={x}
                  y={y}
                  width={width}
                  height={Math.max(1, height)}
                  rx={2}
                  fill={colour}
                  fillOpacity={here ? 1 : 0.6}
                  stroke={here ? "var(--foreground)" : "none"}
                />
              )
            }}
          />
        </BarChart>
      </ChartContainer>
    </div>
  )
}
