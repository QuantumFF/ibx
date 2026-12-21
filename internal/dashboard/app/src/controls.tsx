import {
  Select,
  SelectContent,
  SelectItem,
  SelectItemIndicator,
  SelectTrigger,
  SelectValue,
} from "@ui-sdk/react/select"
import { Check, ChevronDown } from "lucide-react"

const pressable =
  "inline-flex w-fit items-center justify-center gap-2 rounded-md text-sm font-medium outline-none focus-visible:ring-[3px] focus-visible:ring-ring data-pending:opacity-50"

const outlined = `${pressable} border border-input bg-control/30 hover:bg-control/50 focus-visible:border-ring aria-disabled:text-muted-foreground aria-disabled:hover:bg-control/30`

export const button = `${outlined} h-9 px-4`

export const smallButton = `${outlined} h-8 px-3`

export const primary = `${pressable} h-9 bg-primary px-4 text-primary-foreground hover:bg-primary/90 aria-disabled:bg-primary/50 aria-disabled:hover:bg-primary/50`

export const destructive = `${pressable} h-9 border border-destructive bg-destructive/15 px-4 text-destructive hover:bg-destructive/25 focus-visible:ring-destructive aria-disabled:text-destructive/60 aria-disabled:hover:bg-destructive/15`

export const field =
  "w-full min-w-0 rounded-md border border-input bg-control/30 px-3 py-1 text-base outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring aria-invalid:border-destructive md:text-sm"

export const control = `${field} h-9`

export const section = "grid gap-4 rounded-xl border bg-card p-4 [overflow-wrap:anywhere] lg:p-6"

export type Item = { value: string; label: string }

type ChoiceProps = {
  id: string
  items: Item[]
  value: string
  readOnly?: boolean
  onChange: (value: string) => void
}

export function Choice({ id, items, value, readOnly, onChange }: ChoiceProps) {
  return (
    <Select
      items={items}
      value={value}
      readOnly={readOnly}
      onValueChange={(chosen) => typeof chosen === "string" && onChange(chosen)}
    >
      <SelectTrigger id={id} className={`${control} flex items-center justify-between gap-2`}>
        <SelectValue className="truncate" />
        <ChevronDown aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      </SelectTrigger>
      <SelectContent className="max-h-80 min-w-(--anchor-width) overflow-y-auto rounded-md border bg-popover p-1 text-popover-foreground shadow-md">
        {items.map((item) => (
          <SelectItem
            key={item.value}
            value={item.value}
            data-choice={item.value}
            className="flex cursor-default items-center justify-between gap-2 rounded-sm px-2 py-1.5 text-sm [overflow-wrap:anywhere] outline-none data-highlighted:bg-accent"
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
