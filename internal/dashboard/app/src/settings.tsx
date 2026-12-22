import { Button } from "@ui-sdk/react/button"
import { Field, FieldDescription, FieldError, FieldLabel } from "@ui-sdk/react/field"
import { Input } from "@ui-sdk/react/input"
import {
  NumberInput,
  NumberInputControl,
  NumberInputDecrement,
  NumberInputGroup,
  NumberInputIncrement,
} from "@ui-sdk/react/number-input"
import { Minus, Plus } from "lucide-react"
import { type FormEvent, type ReactNode, useEffect, useState } from "react"
import { useFormAct } from "./act"
import type { ChangeSettings, MachineSettings, Setting } from "./api.gen"
import { cn } from "./cn"
import { button, Choice, control, primary, Segments, Toggle } from "./controls"
import { count } from "./format"
import { card } from "./ui"

type Sent = { value: string; was: string }

type Form = { edited: Record<string, string>; saved: Record<string, Sent> }

function keep<T>(record: Record<string, T>, wanted: (name: string, value: T) => boolean) {
  return Object.fromEntries(Object.entries(record).filter(([name, value]) => wanted(name, value)))
}

type Known = { name: string; label: string; help: string }

const groups: { title: string; settings: Known[] }[] = [
  {
    title: "When it takes Runs",
    settings: [
      {
        name: "only_when_idle",
        label: "Only when idle",
        help: "No new Runs while someone is using this Machine.",
      },
      {
        name: "only_when_plugged_in",
        label: "Only when plugged in",
        help: "No new Runs on battery.",
      },
      {
        name: "only_when_others_are_full",
        label: "Last choice",
        help: "Takes a Run only when no other Machine has a free core.",
      },
      {
        name: "not_while_running",
        label: "Not while these programs run",
        help: "Process names, separated by commas.",
      },
    ],
  },
  {
    title: "Limits",
    settings: [
      { name: "run_limit", label: "Runs at once", help: "Further Runs wait in its Queue." },
      {
        name: "unattended_limit",
        label: "Stop unattended Runs after",
        help: "How long a Run goes on after its Sender disconnects.",
      },
      {
        name: "low_priority",
        label: "Low priority",
        help: "Runs give way to everything else on this Machine.",
      },
    ],
  },
]

const heading = new Set(["paused", ...groups.flatMap((g) => g.settings.map((s) => s.name))])

const none = "none"
const stepper =
  "grid size-9 shrink-0 place-items-center text-muted-foreground outline-none hover:bg-accent hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring focus-visible:ring-inset data-disabled:opacity-40 [&>svg]:size-3.5"

type ControlProps = {
  id: string
  value: string
  readOnly: boolean
  onChange: (value: string) => void
}

function Stepper({
  id,
  value,
  min,
  placeholder,
  readOnly,
  onChange,
}: {
  id: string
  value: number | null
  min: number
  placeholder?: string
  readOnly: boolean
  onChange: (value: number | null) => void
}) {
  return (
    <NumberInput value={value} min={min} readOnly={readOnly} onValueChange={onChange}>
      <NumberInputGroup className="flex h-9 w-36 overflow-hidden rounded-md border border-input bg-control/30 focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring">
        <NumberInputDecrement aria-label="Decrease" className={cn(stepper, "border-r")}>
          <Minus aria-hidden="true" />
        </NumberInputDecrement>
        <NumberInputControl
          id={id}
          placeholder={placeholder}
          className="w-full min-w-0 bg-transparent text-center tabular-nums outline-none"
        />
        <NumberInputIncrement aria-label="Increase" className={cn(stepper, "border-l")}>
          <Plus aria-hidden="true" />
        </NumberInputIncrement>
      </NumberInputGroup>
    </NumberInput>
  )
}

function RunLimit({ id, value, readOnly, onChange }: ControlProps) {
  return (
    <Stepper
      id={id}
      value={value === none ? null : Number(value)}
      min={1}
      placeholder="No limit"
      readOnly={readOnly}
      onChange={(n) => onChange(n === null ? none : String(n))}
    />
  )
}

const units = [
  { value: "s", label: "seconds", seconds: 1 },
  { value: "m", label: "minutes", seconds: 60 },
  { value: "h", label: "hours", seconds: 3600 },
]

export function duration(value: string) {
  const plain = /^(\d+)([hms])$/.exec(value)
  if (plain) {
    return { n: Number(plain[1]), unit: plain[2] as string }
  }
  const parts = /^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s)?$/.exec(value)
  if (!parts || value === "") {
    return undefined
  }
  const seconds = Number(parts[1] ?? 0) * 3600 + Number(parts[2] ?? 0) * 60 + Number(parts[3] ?? 0)
  const unit = units.findLast((u) => seconds % u.seconds === 0) ?? units[0]
  return unit && { n: seconds / unit.seconds, unit: unit.value }
}

function Duration({ id, value, readOnly, onChange }: ControlProps) {
  const time = duration(value)
  if (!time) {
    return <Text id={id} value={value} readOnly={readOnly} onChange={onChange} />
  }
  return (
    <div className="flex flex-wrap gap-2">
      <Stepper
        id={id}
        value={time.n}
        min={1}
        readOnly={readOnly}
        onChange={(n) => n !== null && onChange(`${n}${time.unit}`)}
      />
      <div className="w-28">
        <Choice
          id={`${id}-unit`}
          name="Unit"
          items={units}
          value={time.unit}
          readOnly={readOnly}
          onChange={(unit) => onChange(`${time.n}${unit}`)}
        />
      </div>
    </div>
  )
}

function Text({
  id,
  value,
  placeholder,
  readOnly,
  onChange,
}: ControlProps & { placeholder?: string }) {
  return (
    <Input
      id={id}
      value={value}
      placeholder={placeholder}
      readOnly={readOnly}
      onValueChange={onChange}
      autoComplete="off"
      spellCheck={false}
      className={cn(control, "sm:w-64")}
    />
  )
}

const said: Record<string, string> = {
  always: "Always",
  never: "Never",
  "while in use": "While in use",
}

function onOff(s: Setting) {
  return s.choices.length > 0 && s.choices.every((c) => c === "true" || c === "false")
}

function Control({ s, ...props }: ControlProps & { s: Setting }) {
  if (s.name === "run_limit") {
    return <RunLimit {...props} />
  }
  if (s.name === "unattended_limit") {
    return <Duration {...props} />
  }
  if (s.name === "not_while_running") {
    return (
      <Text
        {...props}
        value={props.value === none ? "" : props.value}
        placeholder="None"
        onChange={(value) => props.onChange(value === "" ? none : value)}
      />
    )
  }
  if (s.choices.length === 0) {
    return <Text {...props} />
  }
  if (onOff(s)) {
    return (
      <Toggle
        id={props.id}
        on={props.value === "true"}
        readOnly={props.readOnly}
        onChange={(on) => props.onChange(String(on))}
      />
    )
  }
  return (
    <Segments
      id={props.id}
      items={s.choices.map((c) => ({ value: c, label: said[c] ?? c }))}
      value={props.value}
      readOnly={props.readOnly}
      onChange={props.onChange}
    />
  )
}

function SettingRow({
  label,
  help,
  changed,
  problem,
  small,
  children,
}: {
  label: string
  help: string
  changed: boolean
  problem: string
  small: boolean
  children: ReactNode
}) {
  return (
    <Field
      invalid={problem !== ""}
      className={cn(
        "grid gap-x-6 gap-y-2.5 py-3.5 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center",
        small && "grid-cols-[minmax(0,1fr)_auto] items-center",
      )}
    >
      <div className="grid gap-0.5">
        <span className="flex items-center gap-2">
          <FieldLabel className="font-medium">{label}</FieldLabel>
          {changed && (
            <span className="size-1.5 rounded-full bg-busy" title="Not saved yet">
              <span className="sr-only">Not saved yet</span>
            </span>
          )}
        </span>
        {help && (
          <FieldDescription className="text-xs text-muted-foreground">{help}</FieldDescription>
        )}
        {problem && (
          <FieldError match role="alert" className="text-xs text-destructive">
            {problem}
          </FieldError>
        )}
      </div>
      <div className="min-w-0 sm:justify-self-end">{children}</div>
    </Field>
  )
}

export function SettingsForm({ machine }: { machine: MachineSettings }) {
  const act = useFormAct()
  const [form, setForm] = useState<Form>({ edited: {}, saved: {} })
  const [saving, setSaving] = useState(false)
  const [refused, setRefused] = useState("")
  useEffect(() => {
    const live = new Map(machine.settings.map((s) => [s.name, s.value]))
    setForm(({ edited, saved }) => {
      const kept = keep(saved, (name, sent) => live.get(name) === sent.was)
      return {
        saved: kept,
        edited: keep(
          edited,
          (name, value) => live.has(name) && (name in kept || live.get(name) !== value),
        ),
      }
    })
  }, [machine.settings])
  const acknowledged = (s: Setting) => form.saved[s.name]?.value ?? s.value
  const shown = (s: Setting) => form.edited[s.name] ?? acknowledged(s)
  const edit = (s: Setting, value: string) => {
    setRefused("")
    setForm(({ edited: { [s.name]: _, ...others }, saved }) => ({
      saved,
      edited: value === (saved[s.name]?.value ?? s.value) ? others : { ...others, [s.name]: value },
    }))
  }
  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const sent = form.edited
    const request: ChangeSettings = {
      machine: machine.name,
      settings: machine.settings.map((s) => ({
        name: s.name,
        value: shown(s),
        was: acknowledged(s),
      })),
    }
    const sending = request.settings.filter((s) => s.name in sent)
    setForm(({ edited, saved }) => ({
      edited,
      saved: { ...saved, ...Object.fromEntries(sending.map(({ name, ...s }) => [name, s])) },
    }))
    setSaving(true)
    const notice = await act("/api/machines/settings", request)
    setSaving(false)
    setRefused(notice.problem ? notice.text : "")
    setForm(({ edited, saved }) =>
      notice.problem
        ? { edited, saved: keep(saved, (name) => !(name in sent)) }
        : { edited: keep(edited, (name, value) => sent[name] !== value), saved },
    )
  }
  const unsaved = Object.keys(form.edited).length
  const row = (s: Setting, label: string, help: string) => (
    <SettingRow
      key={s.name}
      label={label}
      help={help}
      changed={s.name in form.edited}
      small={onOff(s)}
      problem={s.name in form.edited && refused.includes(s.name) ? refused : ""}
    >
      <Control
        s={s}
        id={`setting-${machine.name}-${s.name}`}
        value={shown(s)}
        readOnly={saving}
        onChange={(value) => edit(s, value)}
      />
    </SettingRow>
  )
  const unplaced =
    refused !== "" && !Object.keys(form.edited).some((name) => refused.includes(name))
  const others = machine.settings.filter((s) => !heading.has(s.name))
  return (
    <form
      onSubmit={save}
      data-saving={saving}
      className={card}
      aria-label={`Settings of ${machine.name}`}
    >
      {groups.map((group) => {
        const shownHere = group.settings.flatMap((k) => {
          const s = machine.settings.find((each) => each.name === k.name)
          return s ? [{ s, k }] : []
        })
        return (
          <fieldset key={group.title} className="border-b px-4 pt-4 pb-1 lg:px-5">
            <legend className="float-left w-full text-[0.9375rem] font-semibold">
              {group.title}
            </legend>
            <div className="clear-both divide-y">
              {shownHere.map(({ s, k }) => row(s, k.label, k.help))}
            </div>
          </fieldset>
        )
      })}
      {others.length > 0 && (
        <fieldset className="border-b px-4 pt-4 pb-1 lg:px-5">
          <legend className="float-left w-full text-[0.9375rem] font-semibold">Other</legend>
          <div className="clear-both divide-y">{others.map((s) => row(s, s.name, s.hint))}</div>
        </fieldset>
      )}
      <div
        className={cn(
          "flex flex-wrap items-center justify-end gap-2 rounded-b-xl bg-card px-4 py-3 lg:px-5",
          unsaved > 0 && "sticky bottom-16 z-10 border-t lg:bottom-0",
        )}
      >
        {unplaced && (
          <p role="alert" className="w-full text-destructive">
            {refused}
          </p>
        )}
        <p role="status" className="mr-auto text-muted-foreground">
          {saving
            ? "Saving…"
            : unsaved > 0
              ? count(unsaved, "unsaved change", "unsaved changes")
              : ""}
        </p>
        {unsaved > 0 && !saving && (
          <Button
            id={`discard-${machine.name}`}
            className={button}
            onClick={() => {
              setRefused("")
              setForm(({ saved }) => ({ edited: {}, saved }))
            }}
          >
            Discard
          </Button>
        )}
        <Button
          type="submit"
          id={`save-${machine.name}`}
          className={primary}
          disabled={saving || unsaved === 0}
          focusableWhenDisabled
        >
          Save<span className="sr-only"> the settings of {machine.name}</span>
        </Button>
      </div>
    </form>
  )
}
