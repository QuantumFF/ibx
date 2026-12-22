import { useNavigate } from "@tanstack/react-router"
import { Button } from "@ui-sdk/react/button"
import { Field, FieldDescription, FieldLabel } from "@ui-sdk/react/field"
import { Input } from "@ui-sdk/react/input"
import { type FormEvent, useState } from "react"
import type { Runs as Found } from "./api.gen"
import { Choice, control, primary } from "./controls"
import { LiveState, useLive } from "./live"
import { LoggedRunRow, PhaseLegend } from "./logged"

export const searchFields = ["command", "machine", "checkout", "exit", "since", "until"] as const

export type RunsSearch = Partial<Record<(typeof searchFields)[number], string>>

export function runsSearch(search: Record<string, unknown>): RunsSearch {
  const kept: RunsSearch = {}
  for (const name of searchFields) {
    const value = search[name]
    if (value !== undefined && value !== "") {
      kept[name] = String(value)
    }
  }
  return kept
}

type PickProps = {
  id: string
  label: string
  choices: string[]
  value: string
  onChange: (value: string) => void
}

function Pick({ id, label, choices, value, onChange }: PickProps) {
  const items = [{ value: "", label: "Any" }, ...choices.map((c) => ({ value: c, label: c }))]
  return (
    <Field className="grid gap-2">
      <FieldLabel className="text-sm font-medium">{label}</FieldLabel>
      <Choice id={id} items={items} value={value} onChange={onChange} />
    </Field>
  )
}

type TextProps = { id: keyof RunsSearch; label: string; value?: string; describedBy?: string }

function Text({ id, label, value, describedBy }: TextProps) {
  return (
    <Field className="grid gap-2">
      <FieldLabel className="text-sm font-medium">{label}</FieldLabel>
      <Input
        id={id}
        name={id}
        defaultValue={value ?? ""}
        aria-describedby={describedBy}
        className={control}
      />
    </Field>
  )
}

function SearchForm({ search, found }: { search: RunsSearch; found?: Found }) {
  const navigate = useNavigate()
  const [machine, setMachine] = useState(search.machine ?? "")
  const [checkout, setCheckout] = useState(search.checkout ?? "")
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    const typed = Object.fromEntries(
      ["command", "exit", "since", "until"].map((name) => [name, form.get(name)]),
    )
    navigate({ to: "/runs", search: runsSearch({ ...typed, machine, checkout }) })
  }
  return (
    <search aria-label="Runs in the log">
      <form
        onSubmit={submit}
        className="grid gap-4 rounded-xl border bg-card p-4 sm:grid-cols-2 lg:grid-cols-3 lg:p-6"
      >
        <Text id="command" label="Command contains" value={search.command} />
        <Pick
          id="machine"
          label="Machine"
          choices={found?.machines ?? []}
          value={machine}
          onChange={setMachine}
        />
        <Pick
          id="checkout"
          label="Checkout"
          choices={found?.checkouts ?? []}
          value={checkout}
          onChange={setCheckout}
        />
        <Field className="grid gap-2">
          <FieldLabel className="text-sm font-medium">Exit code</FieldLabel>
          <Input id="exit" name="exit" defaultValue={search.exit ?? ""} className={control} />
          <FieldDescription className="text-sm text-muted-foreground">
            A number, or <code>failed</code> for any Run that didn't exit with 0
          </FieldDescription>
        </Field>
        <Text id="since" label="Started after" value={search.since} describedBy="when-hint" />
        <Text id="until" label="Started before" value={search.until} describedBy="when-hint" />
        <p id="when-hint" className="text-sm text-muted-foreground sm:col-span-2 lg:col-span-3">
          A time ago such as <code>2h</code>, a date such as <code>2026-12-18</code>, or a time such
          as <code>2026-12-18T14:00</code>
        </p>
        <p>
          <Button type="submit" className={primary}>
            Search
          </Button>
        </p>
      </form>
    </search>
  )
}

const shownRuns = "100"

export function Runs({ search }: { search: RunsSearch }) {
  const query = new URLSearchParams(search).toString()
  const live = useLive<Found>(`/api/runs?${new URLSearchParams({ ...search, n: shownRuns })}`)
  const found = live.data
  return (
    <div className="grid gap-5">
      <LiveState connection={live.connection} />
      <SearchForm key={query} search={search} found={found} />
      {live.problem && <p role="alert">ibx couldn't read the log: {live.problem}</p>}
      <section
        id="found"
        aria-labelledby="found-heading"
        className="grid gap-4 rounded-xl border bg-card p-4 lg:p-6"
      >
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h2 id="found-heading" className="text-lg font-semibold">
            Found Runs
          </h2>
          {found && found.found.length > 0 && (
            <p className="text-sm text-muted-foreground">
              {found.found.length} shown, newest first
            </p>
          )}
        </div>
        {found?.problem && <p role="alert">{found.problem}</p>}
        {found && !found.problem && found.found.length === 0 && (
          <p className="text-muted-foreground">No Runs in the log match.</p>
        )}
        {found && found.found.length > 0 && (
          <>
            <PhaseLegend />
            <ul className="grid">
              {found.found.map((run) => (
                <LoggedRunRow key={`${run.run}-${run.start}`} run={run} />
              ))}
            </ul>
          </>
        )}
      </section>
    </div>
  )
}
