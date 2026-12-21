import { Meter, MeterIndicator, MeterLabel, MeterTrack } from "@ui-sdk/react/meter"
import { cn } from "./cn"

export function LabelledMeter({
  label,
  value,
  text,
  high = false,
  fill = "bg-primary",
}: {
  label: string
  value: number
  text: string
  high?: boolean
  fill?: string
}) {
  return (
    <Meter value={value} getValueLabel={() => `${value}%, ${text}`} className="grid gap-1.5">
      <div className="flex flex-wrap justify-between gap-x-3 text-sm">
        <MeterLabel className="font-medium [overflow-wrap:anywhere]">{label}</MeterLabel>
        <span aria-hidden="true" className="text-muted-foreground tabular-nums">
          {text}
        </span>
      </div>
      <MeterTrack className="h-2 w-full overflow-hidden rounded-full bg-secondary">
        <MeterIndicator className={cn("h-full rounded-full", high ? "bg-warn" : fill)} />
      </MeterTrack>
    </Meter>
  )
}
