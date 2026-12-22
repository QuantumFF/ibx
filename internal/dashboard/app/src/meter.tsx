import { Meter, MeterIndicator, MeterLabel, MeterTrack } from "@ui-sdk/react/meter"
import type { Readings } from "./api.gen"
import { cn } from "./cn"
import { size } from "./format"

const levels = { ok: "bg-busy", high: "bg-warn", full: "bg-destructive" }

function level(percent: number, full: number) {
  if (percent >= full) {
    return levels.full
  }
  return percent >= 80 ? levels.high : levels.ok
}

export function Gauge({
  label,
  percent,
  value,
  of,
  full = 95,
}: {
  label: string
  percent: number
  value: string
  of?: string
  full?: number
}) {
  return (
    <Meter
      value={percent}
      getValueLabel={() => `${percent}%, ${value}${of ? ` ${of}` : ""}`}
      className="grid min-w-0 content-start gap-1.5"
    >
      <MeterLabel className="text-xs text-muted-foreground">{label}</MeterLabel>
      <MeterTrack className="h-1.5 w-full overflow-hidden rounded-full bg-secondary">
        <MeterIndicator className={cn("h-full rounded-full", level(percent, full))} />
      </MeterTrack>
      <span aria-hidden="true" className="text-xs leading-tight tabular-nums">
        <span className="font-medium">{value}</span>
        {of && <span className="text-muted-foreground"> {of}</span>}
      </span>
    </Meter>
  )
}

export function StorageGauge({ r }: { r: Readings }) {
  if (r.disk_total === 0) {
    return <Unread label="Storage" />
  }
  return (
    <Gauge
      label="Storage"
      percent={r.disk_percent}
      value={`${size(r.disk_free)} free`}
      of={`of ${size(r.disk_total)}`}
      full={90}
    />
  )
}

function Unread({ label }: { label: string }) {
  return (
    <div className="grid content-start gap-1.5 text-xs text-muted-foreground">
      <span>{label}</span>
      <span>not reported</span>
    </div>
  )
}

export function Gauges({ r }: { r: Readings }) {
  return (
    <>
      <Gauge
        label="Load"
        percent={r.load_percent}
        value={r.load.toFixed(1)}
        of={`of ${r.cores} cores`}
        full={100}
      />
      <Gauge
        label="Memory"
        percent={r.memory_percent}
        value={`${size(r.memory_total - r.memory_used)} free`}
        of={`of ${size(r.memory_total)}`}
      />
      <StorageGauge r={r} />
    </>
  )
}
