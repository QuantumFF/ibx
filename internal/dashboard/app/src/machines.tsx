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
import { button, Choice, control, destructive, primary, section } from "./controls"
import { LiveState, useLive } from "./live"
import { useNotice } from "./notice"
import { useTerminal } from "./terminal"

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

type Sent = { value: string; was: string }

type Form = { edited: Record<string, string>; saved: Record<string, Sent> }

function keep<T>(record: Record<string, T>, wanted: (name: string, value: T) => boolean) {
  return Object.fromEntries(Object.entries(record).filter(([name, value]) => wanted(name, value)))
}

function SettingsForm({ machine }: { machine: MachineSettings }) {
  const act = useAct()
  const [form, setForm] = useState<Form>({ edited: {}, saved: {} })
  const [saving, setSaving] = useState(false)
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
  const edit = (s: Setting, value: string) =>
    setForm(({ edited: { [s.name]: _, ...others }, saved }) => ({
      saved,
      edited: value === (saved[s.name]?.value ?? s.value) ? others : { ...others, [s.name]: value },
    }))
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
    setForm(({ edited, saved }) =>
      notice.problem
        ? { edited, saved: keep(saved, (name) => !(name in sent)) }
        : { edited: keep(edited, (name, value) => sent[name] !== value), saved },
    )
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
                  items={s.choices.map((choice) => ({ value: choice, label: choice }))}
                  value={shown(s)}
                  readOnly={saving}
                  onChange={(value) => edit(s, value)}
                />
              ) : (
                <Input
                  id={id}
                  name={s.name}
                  value={shown(s)}
                  readOnly={saving}
                  onValueChange={(value) => edit(s, value)}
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
    <li data-machine={machine.name} className={section}>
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
        className="overflow-x-auto rounded-md border bg-control/30 p-3 font-mono text-sm whitespace-pre-wrap"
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
