import { Meter, MeterIndicator, MeterLabel, MeterTrack } from "@ui-sdk/react/meter"
import type { Readings } from "./api.gen"
import { cn } from "./cn"
import { size } from "./format"

export function fullness(percent: number) {
  if (percent < 90) {
    return "fine"
  }
  return percent < 97 ? "warn" : "bad"
}

const fills = { fine: "bg-level", warn: "bg-warn", bad: "bg-destructive" }

export function Gauge({
  label,
  percent,
  value,
  of,
  fills: full = false,
  short = false,
  small = short,
}: {
  label: string
  percent: number
  value: string
  of?: string
  fills?: boolean
  short?: boolean
  small?: boolean
}) {
  return (
    <Meter
      value={percent}
      getValueLabel={() => `${percent}%, ${value}${of ? ` ${of}` : ""}`}
      className="grid min-w-0 content-start gap-1.5"
    >
      <MeterLabel className="text-xs text-muted-foreground">{label}</MeterLabel>
      <MeterTrack className="h-1 w-full overflow-hidden rounded-full bg-secondary">
        <MeterIndicator
          className={cn("h-full rounded-full", fills[full ? fullness(percent) : "fine"])}
        />
      </MeterTrack>
      <span
        aria-hidden="true"
        className={cn("text-xs leading-tight tabular-nums", !small && "sm:text-sm")}
      >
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
      fills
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
        small={short}
      />
      <Gauge
        label="Memory"
        percent={r.memory_percent}
        value={`${size(r.memory_total - r.memory_used)} free`}
        of={`of ${size(r.memory_total)}`}
        fills
        short={short}
      />
      <StorageGauge r={r} short={short} />
    </>
  )
}
