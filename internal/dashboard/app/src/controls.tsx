import {
  SegmentedControl,
  SegmentedControlIndicator,
  SegmentedControlItem,
} from "@ui-sdk/react/segmented-control"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectItemIndicator,
  SelectTrigger,
  SelectValue,
} from "@ui-sdk/react/select"
import { Switch, SwitchThumb } from "@ui-sdk/react/switch"
import { Check, ChevronDown } from "lucide-react"
import type { ReactNode } from "react"

const pressable =
  "inline-flex w-fit shrink-0 items-center justify-center gap-2 rounded-md text-sm font-medium whitespace-nowrap outline-none focus-visible:ring-[3px] focus-visible:ring-ring data-pending:opacity-50 [&>svg]:size-4 [&>svg]:shrink-0"

const outlined = `${pressable} border border-input bg-control/30 text-foreground hover:bg-control/50 focus-visible:border-ring aria-disabled:text-muted-foreground aria-disabled:hover:bg-control/30`

const tall = "h-9 max-sm:h-11"

export const button = `${outlined} ${tall} px-4`

export const smallButton = `${outlined} h-8 px-3 max-sm:h-11`

export const primary = `${pressable} ${tall} bg-primary px-4 text-primary-foreground hover:bg-primary/85 aria-disabled:bg-secondary aria-disabled:text-muted-foreground aria-disabled:hover:bg-secondary`

export const destructive = `${pressable} disabled:opacity-50 aria-disabled:opacity-50 ${tall} border border-destructive/70 px-4 text-destructive hover:bg-destructive/15 focus-visible:ring-destructive aria-disabled:text-destructive/60 aria-disabled:hover:bg-transparent`

export const field =
  "w-full min-w-0 rounded-md border border-input bg-control/30 px-3 py-1 text-base outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring aria-invalid:border-destructive md:text-sm"

export const control = `${field} ${tall}`

export const iconButton = `${pressable} relative size-8 max-sm:after:absolute max-sm:after:-inset-1.5 text-muted-foreground hover:bg-accent hover:text-foreground`

const plain = `${pressable} h-8 px-2.5 max-sm:h-11`

export const action = `${plain} hover:bg-accent`

export const removal = `${plain} text-destructive hover:bg-destructive/15 focus-visible:ring-destructive`

export const outlinedIconButton = `${outlined} size-9`

export const footer = "flex flex-wrap items-center justify-end gap-2 max-sm:[&>button]:flex-1"

export const textLink =
  "relative rounded-sm max-sm:after:absolute max-sm:after:-inset-3 text-muted-foreground underline-offset-4 outline-none hover:text-foreground hover:underline focus-visible:ring-[3px] focus-visible:ring-ring"

export const onward =
  "relative max-sm:after:absolute max-sm:after:-inset-3 inline-flex shrink-0 items-center gap-0.5 rounded-sm font-medium text-foreground underline-offset-4 outline-none hover:underline focus-visible:ring-[3px] focus-visible:ring-ring [&>svg]:size-4 [&>svg]:text-muted-foreground"

const tabs = "flex w-fit gap-0.5 rounded-lg border bg-card p-0.5"

export function Tabs({ label, children }: { label: string; children: ReactNode }) {
  return (
    <nav aria-label={label} className={tabs}>
      {children}
    </nav>
  )
}

export const tabLink =
  "inline-flex items-center rounded-md px-3 py-1.5 text-muted-foreground outline-none max-sm:min-h-11 hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring aria-[current]:bg-secondary aria-[current]:font-medium aria-[current]:text-foreground"

export type Item = { value: string; label: string }

type ChoiceProps = {
  id: string
  items: Item[]
  value: string
  readOnly?: boolean
  name?: string
  onChange: (value: string) => void
}

export function Choice({ id, items, value, readOnly, name, onChange }: ChoiceProps) {
  return (
    <Select
      items={items}
      value={value}
      readOnly={readOnly}
      onValueChange={(chosen) => typeof chosen === "string" && onChange(chosen)}
    >
      <SelectTrigger
        id={id}
        aria-label={name}
        className={`${control} flex items-center justify-between gap-2`}
      >
        <SelectValue className="truncate" />
        <ChevronDown aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      </SelectTrigger>
      <SelectContent className="z-40 max-h-80 min-w-(--anchor-width) overflow-y-auto rounded-md border bg-popover p-1 text-popover-foreground shadow-md">
        {items.map((item) => (
          <SelectItem
            key={item.value}
            value={item.value}
            data-choice={item.value}
            className="flex cursor-default items-center justify-between gap-2 rounded-sm px-2 py-1.5 text-sm max-sm:min-h-11 [overflow-wrap:anywhere] outline-none data-highlighted:bg-accent"
          >
            {item.label}
            <SelectItemIndicator>
              <Check aria-hidden="true" className="size-4" />
            </SelectItemIndicator>
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

type SegmentsProps = {
  id: string
  name?: string
  items: Item[]
  value: string | null
  readOnly?: boolean
  onChange: (value: string) => void
}

export function Segments({ id, name, items, value, readOnly, onChange }: SegmentsProps) {
  return (
    <SegmentedControl
      id={id}
      aria-label={name}
      value={value}
      readOnly={readOnly}
      onValueChange={(chosen) => typeof chosen === "string" && onChange(chosen)}
      className="relative isolate inline-flex h-9 w-fit max-w-full rounded-md max-sm:h-11 max-sm:w-full border border-input bg-control/30 p-0.5"
    >
      <SegmentedControlIndicator className="absolute top-(--segmented-control-indicator-top) left-(--segmented-control-indicator-left) -z-10 h-(--segmented-control-indicator-height) w-(--segmented-control-indicator-width) rounded-[5px] bg-secondary not-data-visible:hidden data-[activation-direction=left]:transition-[left,width] data-[activation-direction=right]:transition-[left,width] motion-reduce:transition-none" />
      {items.map((item) => (
        <SegmentedControlItem
          key={item.value}
          id={`${id}-${item.value.replaceAll(" ", "-")}`}
          value={item.value}
          className="inline-flex items-center justify-center rounded-[5px] px-3 text-sm max-sm:flex-1 max-sm:px-1.5 max-sm:text-[0.8125rem] whitespace-nowrap text-muted-foreground outline-none hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring data-checked:font-medium data-checked:text-foreground"
        >
          {item.label}
        </SegmentedControlItem>
      ))}
    </SegmentedControl>
  )
}

type ToggleProps = {
  id: string
  on: boolean
  readOnly?: boolean
  onChange: (on: boolean) => void
}

export function Toggle({ id, on, readOnly, onChange }: ToggleProps) {
  return (
    <Switch
      id={id}
      checked={on}
      readOnly={readOnly}
      onCheckedChange={onChange}
      className="relative inline-flex h-6 w-11 after:absolute after:-inset-2.5 shrink-0 items-center rounded-full border border-input bg-control/30 p-0.5 outline-none focus-visible:ring-[3px] focus-visible:ring-ring data-checked:border-primary data-checked:bg-primary"
    >
      <SwitchThumb className="block size-4.5 rounded-full bg-foreground transition-transform data-checked:translate-x-5 data-checked:bg-primary-foreground motion-reduce:transition-none" />
    </Switch>
  )
}
