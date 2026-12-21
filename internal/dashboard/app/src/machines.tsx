import { Button } from "@ui-sdk/react/button"
import { Field, FieldDescription, FieldLabel } from "@ui-sdk/react/field"
import { Input } from "@ui-sdk/react/input"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectItemIndicator,
  SelectTrigger,
  SelectValue,
} from "@ui-sdk/react/select"
import { Check, ChevronDown } from "lucide-react"
import { type FormEvent, useEffect, useState } from "react"
import { useAct } from "./act"
import type { ChangeSettings, MachineSettings, Pause, Setting } from "./api.gen"
import { LiveState, useLive } from "./live"

const button =
  "inline-flex h-9 w-fit items-center rounded-md border bg-input/30 px-4 text-sm font-medium outline-none hover:bg-input/50 focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-disabled:opacity-50 data-pending:opacity-50"

const control =
  "h-9 w-full min-w-0 rounded-md border border-input bg-input/30 px-3 text-sm outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50"

function PauseButton({ machine }: { machine: MachineSettings }) {
  const act = useAct()
  const request: Pause = { machine: machine.name, paused: !machine.paused }
  return (
    <Button
      id={`${machine.paused ? "resume" : "pause"}-${machine.name}`}
      className={button}
      onClick={() => act("/api/machines/pause", request)}
    >
      {machine.paused ? "Resume" : "Pause"} {machine.name}
    </Button>
  )
}

type ChoiceProps = {
  id: string
  setting: Setting
  chosen?: string
  choose: (value: string) => void
}

function Choice({ id, setting, chosen, choose }: ChoiceProps) {
  return (
    <Select
      name={setting.name}
      items={setting.choices}
      value={chosen ?? setting.value}
      onValueChange={(value) => typeof value === "string" && choose(value)}
    >
      <SelectTrigger id={id} className={`${control} flex items-center justify-between gap-2`}>
        <SelectValue />
        <ChevronDown aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      </SelectTrigger>
      <SelectContent className="min-w-(--anchor-width) rounded-md border bg-popover p-1 text-popover-foreground shadow-md">
        {setting.choices.map((choice) => (
          <SelectItem
            key={choice}
            value={choice}
            data-choice={choice}
            className="flex cursor-default items-center justify-between gap-2 rounded-sm px-2 py-1.5 text-sm outline-none data-highlighted:bg-accent"
          >
            {choice}
            <SelectItemIndicator>
              <Check aria-hidden="true" className="size-4" />
            </SelectItemIndicator>
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

function SettingsForm({ machine }: { machine: MachineSettings }) {
  const act = useAct()
  const [chosen, setChosen] = useState<Record<string, string>>({})
  const [saving, setSaving] = useState(false)
  useEffect(() => {
    setChosen((was) => {
      const kept = Object.entries(was).filter(([name, value]) =>
        machine.settings.some((s) => s.name === name && s.value !== value),
      )
      return kept.length === Object.keys(was).length ? was : Object.fromEntries(kept)
    })
  }, [machine.settings])
  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const request: ChangeSettings = {
      machine: machine.name,
      settings: machine.settings.map((s) => ({
        name: s.name,
        value: String(form.get(s.name) ?? s.value),
        was: s.value,
      })),
    }
    setSaving(true)
    await act("/api/machines/settings", request)
    setSaving(false)
  }
  return (
    <form onSubmit={save} className="grid gap-4">
      <fieldset className="grid gap-4 sm:grid-cols-2">
        <legend className="mb-3 font-medium">Settings of {machine.name}</legend>
        {machine.settings.map((s) => {
          const id = `setting-${machine.name}-${s.name}`
          return (
            <Field key={s.name} className="grid content-start gap-1.5">
              <FieldLabel className="font-mono text-sm">{s.name}</FieldLabel>
              {s.choices.length ? (
                <Choice
                  id={id}
                  setting={s}
                  chosen={chosen[s.name]}
                  choose={(value) => setChosen((c) => ({ ...c, [s.name]: value }))}
                />
              ) : (
                <Input
                  id={id}
                  name={s.name}
                  defaultValue={s.value}
                  autoComplete="off"
                  spellCheck={false}
                  className={control}
                />
              )}
              {s.hint && (
                <FieldDescription className="text-sm text-muted-foreground">
                  {s.hint}
                </FieldDescription>
              )}
            </Field>
          )
        })}
      </fieldset>
      <Button
        type="submit"
        id={`save-${machine.name}`}
        className={button}
        disabled={saving}
        focusableWhenDisabled
      >
        Save the settings of {machine.name}
      </Button>
    </form>
  )
}

function MachineCard({ machine }: { machine: MachineSettings }) {
  return (
    <li
      data-machine={machine.name}
      className="grid gap-4 rounded-xl border bg-card p-4 [overflow-wrap:anywhere] lg:p-6"
    >
      <h2 className="text-lg font-semibold">
        {machine.name}
        {machine.sender && (
          <span className="ml-2 rounded-full border px-2 py-0.5 text-xs font-normal text-muted-foreground">
            this computer
          </span>
        )}
      </h2>
      {machine.unchangeable ? (
        <p data-unchangeable>
          These settings can't be shown or changed now: {machine.unchangeable}
        </p>
      ) : (
        <>
          <p data-paused>{machine.paused ? "Paused: takes no new Runs." : "Takes Runs."}</p>
          <PauseButton machine={machine} />
          <SettingsForm machine={machine} />
        </>
      )}
    </li>
  )
}

export function Machines() {
  const live = useLive<MachineSettings[]>("/api/machines/settings")
  return (
    <div className="grid gap-5">
      <LiveState connection={live.connection} />
      <p>
        Saving sends only the settings you changed, as <code>ibx machine set</code> does in a
        terminal, so it keeps what another Sender changed meanwhile.
      </p>
      {live.problem && <p role="alert">ibx couldn't read the Pool: {live.problem}</p>}
      {live.data?.length === 0 && <p>The Pool has no Machines.</p>}
      <ul className="grid gap-4">
        {live.data?.map((machine) => (
          <MachineCard key={machine.name} machine={machine} />
        ))}
      </ul>
      <section
        aria-labelledby="add-heading"
        className="grid gap-2 rounded-xl border bg-card p-4 lg:p-6"
      >
        <h2 id="add-heading" className="text-lg font-semibold">
          Add or remove a Machine
        </h2>
        <p>
          <a id="manage-machines" href="/machines/manage" className="underline underline-offset-4">
            Add or remove Machines
          </a>{" "}
          on their own page, or run <code>ibx machine add NAME</code> in a terminal.
        </p>
      </section>
    </div>
  )
}
