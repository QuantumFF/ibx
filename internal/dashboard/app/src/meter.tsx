import { Meter, MeterIndicator, MeterLabel, MeterTrack } from "@ui-sdk/react/meter"
import type { Readings } from "./api.gen"
import { cn } from "./cn"
import { size } from "./format"

type Limits = { warn: number; bad: number }

function level(percent: number, limits?: Limits) {
  if (!limits || percent < limits.warn) {
    return "bg-level"
  }
  return percent < limits.bad ? "bg-warn" : "bg-destructive"
}

export function Gauge({
  label,
  percent,
  value,
  of,
  limits,
  short = false,
}: {
  label: string
  percent: number
  value: string
  of?: string
  limits?: Limits
  short?: boolean
}) {
  return (
    <Meter
      value={percent}
      getValueLabel={() => `${percent}%, ${value}${of ? ` ${of}` : ""}`}
      className="grid min-w-0 content-start gap-1.5"
    >
      <MeterLabel className="text-xs text-muted-foreground">{label}</MeterLabel>
      <MeterTrack className="h-1 w-full overflow-hidden rounded-full bg-secondary">
        <MeterIndicator className={cn("h-full rounded-full", level(percent, limits))} />
      </MeterTrack>
      <span aria-hidden="true" className="text-xs leading-tight tabular-nums">
        <span className="font-medium">{value}</span>
        {of && <span className={cn("text-muted-foreground", short && "max-sm:hidden")}> {of}</span>}
      </span>
    </Meter>
  )
}

function StorageGauge({ r, short }: { r: Readings; short?: boolean }) {
  if (r.disk_total === 0) {
    return <Unread label="Storage" />
  }
  return (
    <Gauge
      label="Storage"
      percent={r.disk_percent}
      value={`${size(r.disk_free)} free`}
      of={`of ${size(r.disk_total)}`}
      limits={{ warn: 80, bad: 90 }}
      short={short}
    />
  )
}

function Unread({ label }: { label: string }) {
  return (
    <div className="grid content-start gap-1.5 text-xs text-muted-foreground">
      <span>{label}</span>
      <span aria-hidden="true" className="h-1" />
      <span>not reported</span>
    </div>
  )
}

export function Gauges({ r, short = false }: { r: Readings; short?: boolean }) {
  return (
    <>
      <Gauge
        label="Load"
        percent={r.load_percent}
        value={r.load.toFixed(1)}
        of={`of ${r.cores} cores`}
      />
      <Gauge
        label="Memory"
        percent={r.memory_percent}
        value={`${size(r.memory_total - r.memory_used)} free`}
        of={`of ${size(r.memory_total)}`}
        limits={{ warn: 90, bad: 97 }}
        short={short}
      />
      <StorageGauge r={r} short={short} />
    </>
  )
}
