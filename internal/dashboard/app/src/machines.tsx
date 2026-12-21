import {
  AlertDialog,
  AlertDialogBackdrop,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@ui-sdk/react/alert-dialog"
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
import { type FormEvent, useEffect, useRef, useState } from "react"
import { ask, useAct } from "./act"
import type {
  ChangeSettings,
  MachineCheck,
  MachineSettings,
  NamedMachine,
  Pause,
  RemoveMachine,
  Setting,
  Suggestions,
} from "./api.gen"
import { LiveState, useLive } from "./live"
import { useNotice } from "./notice"
import { useTerminal } from "./terminal"

const button =
  "inline-flex h-9 w-fit items-center rounded-md border bg-input/30 px-4 text-sm font-medium outline-none hover:bg-input/50 focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-disabled:opacity-50 data-pending:opacity-50"

const primary =
  "inline-flex h-9 w-fit items-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground outline-none hover:bg-primary/90 focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-disabled:opacity-50 data-pending:opacity-50"

const destructive =
  "inline-flex h-9 w-fit items-center rounded-md border border-destructive/60 bg-destructive/15 px-4 text-sm font-medium text-destructive outline-none hover:bg-destructive/25 focus-visible:ring-[3px] focus-visible:ring-destructive/50 aria-disabled:opacity-50 data-pending:opacity-50"

const section = "grid gap-4 rounded-xl border bg-card p-4 [overflow-wrap:anywhere] lg:p-6"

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
  const [edited, setEdited] = useState<Record<string, string>>({})
  const [saving, setSaving] = useState(false)
  useEffect(() => {
    setEdited((was) => {
      const kept = Object.entries(was).filter(([name, value]) =>
        machine.settings.some((s) => s.name === name && s.value !== value),
      )
      return kept.length === Object.keys(was).length ? was : Object.fromEntries(kept)
    })
  }, [machine.settings])
  const edit = (name: string, value: string) => setEdited((e) => ({ ...e, [name]: value }))
  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const request: ChangeSettings = {
      machine: machine.name,
      settings: machine.settings.map((s) => ({
        name: s.name,
        value: edited[s.name] ?? s.value,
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
                  chosen={edited[s.name]}
                  choose={(value) => edit(s.name, value)}
                />
              ) : (
                <Input
                  id={id}
                  name={s.name}
                  value={edited[s.name] ?? s.value}
                  onValueChange={(value) => edit(s.name, value)}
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

function RemoveButton({ machine, forget }: { machine: string; forget: boolean }) {
  const run = useAct()
  const trigger = useRef<HTMLButtonElement>(null)
  const removed = useRef(false)
  const remove = async () => {
    const request: RemoveMachine = { machine, forget }
    removed.current = !(await run("/api/machines/remove", request)).problem
  }
  const question = forget ? `Take ${machine} out of the Pool?` : `Remove ${machine}?`
  const answer = forget ? `Take ${machine} out of the Pool` : `Remove ${machine}`
  return (
    <AlertDialog pendingAnnouncement={`Removing ${machine}`}>
      <AlertDialogTrigger
        ref={trigger}
        id={`${forget ? "forget" : "remove"}-${machine}`}
        className={button}
        onClick={() => {
          removed.current = false
        }}
      >
        {answer}
      </AlertDialogTrigger>
      <AlertDialogBackdrop className="fixed inset-0 bg-black/70" />
      <AlertDialogContent
        finalFocus={() => (removed.current ? document.getElementById("notice") : trigger.current)}
        className="fixed inset-0 m-auto grid h-fit w-[calc(100%-2rem)] max-w-md gap-4 rounded-xl border bg-card p-6 text-card-foreground shadow-lg [overflow-wrap:anywhere]"
      >
        <AlertDialogTitle className="text-lg font-semibold">{question}</AlertDialogTitle>
        <AlertDialogDescription className="text-muted-foreground">
          {forget
            ? `ibx forgets ${machine} on this computer and leaves its Mirrors and helper on it.`
            : `ibx deletes its Mirrors and helper on ${machine} and forgets it on this computer.`}
        </AlertDialogDescription>
        <p className="flex flex-wrap gap-2">
          <AlertDialogClose className={button}>Keep {machine}</AlertDialogClose>
          <AlertDialogClose
            id="confirm-remove"
            value="confirm"
            action={remove}
            className={destructive}
          >
            {answer}
          </AlertDialogClose>
        </p>
      </AlertDialogContent>
    </AlertDialog>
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
      {!machine.sender && (
        <p className="flex flex-wrap gap-2">
          {machine.unchangeable && <RemoveButton machine={machine.name} forget />}
          <RemoveButton machine={machine.name} forget={false} />
        </p>
      )}
    </li>
  )
}

function useSuggestions() {
  const [suggestions, setSuggestions] = useState<Suggestions>()
  useEffect(() => {
    let current = true
    fetch("/api/machines/suggestions")
      .then((response) => (response.ok ? (response.json() as Promise<Suggestions>) : undefined))
      .then((found) => current && found && setSuggestions(found))
      .catch(() => {})
    return () => {
      current = false
    }
  }, [])
  return suggestions
}

function CheckReport({
  check,
  terminal,
  done,
}: {
  check: MachineCheck
  terminal?: boolean
  done: () => void
}) {
  const run = useAct()
  const request: NamedMachine = { machine: check.machine }
  const answer = async (path: string) => {
    if (!(await run(path, request)).problem) {
      done()
    }
  }
  return (
    <section aria-labelledby="check-heading" className="grid gap-3">
      <h3 id="check-heading" className="font-semibold">
        Check of {check.machine}
      </h3>
      <pre
        data-check
        className="overflow-x-auto rounded-md border bg-input/30 p-3 font-mono text-sm whitespace-pre-wrap"
      >
        {check.report}
      </pre>
      {check.approvable && terminal && (
        <p className="flex flex-wrap gap-2">
          <Button id="approve-add" className={primary} onClick={() => answer("/api/machines/add")}>
            Install and add {check.machine}
          </Button>
          <Button
            id="decline-add"
            className={button}
            onClick={() => answer("/api/machines/decline")}
          >
            Don't add {check.machine}
          </Button>
        </p>
      )}
      {!check.problem && terminal === false && (
        <p>
          To add {check.machine}, start <code>ibx dashboard</code> in an interactive terminal, or
          run <code>ibx machine add {check.machine}</code> in one.
        </p>
      )}
    </section>
  )
}

function AddMachine() {
  const say = useNotice()
  const terminal = useTerminal()
  const suggestions = useSuggestions()
  const name = useRef<HTMLInputElement>(null)
  const [check, setCheck] = useState<MachineCheck>()
  const [checking, setChecking] = useState(false)
  const checkMachine = async (machine: string) => {
    const request: NamedMachine = { machine }
    setChecking(true)
    const checked = await ask<MachineCheck>("/api/machines/check", request)
    setChecking(false)
    setCheck(checked.answer)
    if (checked.problem) {
      say(checked.problem)
    } else if (checked.answer.problem) {
      say({ text: checked.answer.problem, problem: true })
    } else {
      say({ text: `Checked ${machine}.`, problem: false })
    }
  }
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    void checkMachine(name.current?.value.trim() ?? "")
  }
  const done = () => {
    setCheck(undefined)
    if (name.current) {
      name.current.value = ""
      name.current.focus()
    }
  }
  const suggested = suggestions?.machines ?? []
  return (
    <section id="add" aria-labelledby="add-heading" className={section}>
      <h2 id="add-heading" className="text-lg font-semibold">
        Add a Machine
      </h2>
      {terminal === false && (
        <p className="text-muted-foreground">
          This dashboard started without an interactive terminal, so it checks Machines but doesn't
          add them. To add one, start <code>ibx dashboard</code> in an interactive terminal, or run{" "}
          <code>ibx machine add NAME</code> in one.
        </p>
      )}
      <form onSubmit={submit} className="grid gap-2">
        <Field className="grid gap-1.5">
          <FieldLabel className="font-medium">SSH name</FieldLabel>
          <div className="flex flex-wrap gap-2">
            <Input
              ref={name}
              id="add-name"
              name="machine"
              required
              autoComplete="off"
              spellCheck={false}
              list={suggested.length ? "suggested" : undefined}
              className={`${control} sm:max-w-xs`}
            />
            <Button
              type="submit"
              id="check-add"
              className={primary}
              disabled={checking}
              focusableWhenDisabled
            >
              Check it
            </Button>
          </div>
          <FieldDescription className="text-sm text-muted-foreground">
            ibx connects over SSH, checks the Machine and shows what it will install. Nothing is
            installed until you agree.
          </FieldDescription>
        </Field>
      </form>
      {check && <CheckReport check={check} terminal={terminal} done={done} />}
      {suggested.length > 0 && (
        <>
          <datalist id="suggested">
            {suggested.map((s) => (
              <option key={s.name} value={s.name} />
            ))}
          </datalist>
          <h3 className="font-semibold">Suggested</h3>
          <ul className="grid gap-2">
            {suggested.map((s) => (
              <li
                key={s.name}
                data-suggested={s.name}
                className="flex flex-wrap items-center gap-3"
              >
                <Button
                  id={`check-${s.name}`}
                  className={button}
                  disabled={checking}
                  focusableWhenDisabled
                  onClick={() => checkMachine(s.name)}
                >
                  Check {s.name}
                </Button>
                <span className="text-sm text-muted-foreground">
                  from {s.from.join(", ")}
                  {s.offline && ", offline"}
                </span>
              </li>
            ))}
          </ul>
        </>
      )}
      {suggestions?.notes.map((note) => (
        <p key={note} className="text-sm text-muted-foreground">
          {note}
        </p>
      ))}
      {suggestions?.problem && (
        <p className="text-sm text-muted-foreground">{suggestions.problem}</p>
      )}
    </section>
  )
}

export function Machines() {
  const live = useLive<MachineSettings[]>("/api/machines/settings")
  return (
    <div className="grid gap-5">
      <LiveState connection={live.connection} />
      <AddMachine />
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
    </div>
  )
}
