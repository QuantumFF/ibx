import { Button } from "@ui-sdk/react/button"
import { Field, FieldDescription, FieldError, FieldLabel } from "@ui-sdk/react/field"
import { Input } from "@ui-sdk/react/input"
import { Check, X } from "lucide-react"
import { type FormEvent, type ReactNode, useEffect, useRef, useState } from "react"
import { ask, useAct } from "./act"
import type { Install, MachineCheck, NamedMachine, Suggestions } from "./api.gen"
import { cn } from "./cn"
import { button, control, footer, primary, smallButton } from "./controls"
import { size } from "./format"
import { useTerminal } from "./terminal"
import { Breakable, Callout, card, Panel } from "./ui"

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

function verdict(check: MachineCheck) {
  return check.problem ? `${check.machine} can't join yet` : `${check.machine} is ready to join`
}

function Row({ term, children }: { term: string; children: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 py-2 first:pt-0">
      <dt className="shrink-0">{term}</dt>
      <dd className="flex flex-wrap justify-end gap-x-3 gap-y-1 text-right text-muted-foreground tabular-nums [overflow-wrap:anywhere]">
        {children}
      </dd>
    </div>
  )
}

function InstallPlan({ install }: { install: Install }) {
  const parts = [
    {
      what: "Helper",
      note: install.present ? "already there" : size(install.size),
      at: install.helper,
    },
    { what: "Mirrors", note: "as Runs need them", at: install.mirrors },
    { what: "Run records", note: "as Runs need them", at: install.records },
  ]
  return (
    <div className="grid content-start gap-3">
      <h3 className="text-xs text-muted-foreground">What ibx will install</h3>
      <ul className="grid divide-y">
        {parts.map((p) => (
          <li key={p.what} className="grid gap-0.5 py-2 first:pt-0">
            <span className="flex items-baseline justify-between gap-4">
              {p.what}
              <span className="text-xs text-muted-foreground">{p.note}</span>
            </span>
            <code className="font-mono text-xs text-muted-foreground [overflow-wrap:anywhere]">
              <Breakable text={p.at} />
            </code>
          </li>
        ))}
      </ul>
    </div>
  )
}

function CheckReport({
  check,
  terminal,
  done,
}: {
  check: MachineCheck
  terminal?: boolean
  done: (added: boolean) => void
}) {
  const run = useAct()
  const request: NamedMachine = { machine: check.machine }
  const answer = async (path: string, added: boolean) => {
    if (!(await run(path, request)).problem) {
      done(added)
    }
  }
  return (
    <section aria-labelledby="check-heading" className={cn(card, "overflow-hidden")}>
      <h2 id="check-heading" className="px-4 pt-4 text-[0.9375rem] font-semibold lg:px-5">
        {verdict(check)}
      </h2>
      <div data-check className="grid gap-x-10 gap-y-5 px-4 py-4 lg:grid-cols-2 lg:px-5">
        <div className="grid content-start gap-3">
          <h3 className="text-xs text-muted-foreground">What ibx found</h3>
          <dl className="grid divide-y">
            <Row term="Connection">SSH works</Row>
            <Row term="System">{check.system}</Row>
            <Row term="Tools">
              {check.tools.map((t) => (
                <span
                  key={t.name}
                  className="inline-flex items-baseline gap-1 font-mono text-xs [&>svg]:self-center"
                >
                  {t.found ? (
                    <Check aria-hidden="true" className="size-3.5 text-ok" />
                  ) : (
                    <X aria-hidden="true" className="size-3.5 text-destructive" />
                  )}
                  {t.name}
                  <span className={t.found ? "sr-only" : "text-destructive"}>
                    {t.found ? "found" : "missing"}
                  </span>
                </span>
              ))}
            </Row>
            <Row term="Storage">
              {size(check.disk_free)} free of {size(check.disk_total)}
            </Row>
            <Row term="Memory">
              {size(check.memory_free)} free of {size(check.memory_all)}
            </Row>
          </dl>
        </div>
        {check.install && <InstallPlan install={check.install} />}
      </div>
      <div className="grid gap-3 border-t px-4 py-3 lg:px-5">
        {check.problem && <p className="text-destructive">{check.problem}</p>}
        {check.approvable && terminal && (
          <p className={cn(footer, "sm:flex-row-reverse sm:justify-start")}>
            <Button
              id="approve-add"
              className={primary}
              onClick={() => answer("/api/machines/add", true)}
            >
              Install and add {check.machine}
            </Button>
            <Button
              id="decline-add"
              className={button}
              onClick={() => answer("/api/machines/decline", false)}
            >
              Don't add it
            </Button>
          </p>
        )}
        {!check.problem && terminal === false && (
          <p>
            Run <code className="font-mono">ibx machine add {check.machine}</code> in a terminal to
            add it.
          </p>
        )}
      </div>
    </section>
  )
}

export function AddMachine({ added }: { added: (machine: string) => void }) {
  const terminal = useTerminal()
  const suggestions = useSuggestions()
  const name = useRef<HTMLInputElement>(null)
  const [check, setCheck] = useState<MachineCheck>()
  const [checking, setChecking] = useState("")
  const [refused, setRefused] = useState("")
  const checkMachine = async (machine: string) => {
    const request: NamedMachine = { machine }
    setChecking(machine)
    setRefused("")
    const checked = await ask<MachineCheck>("/api/machines/check", request)
    setChecking("")
    setCheck(checked.answer)
    if (checked.problem) {
      setRefused(checked.problem.text)
    }
  }
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    void checkMachine(name.current?.value.trim() ?? "")
  }
  const done = (joined: boolean) => {
    const machine = check?.machine
    setCheck(undefined)
    if (joined && machine) {
      added(machine)
    } else if (name.current) {
      name.current.value = ""
      name.current.focus()
    }
  }
  const suggested = suggestions?.machines ?? []
  const notes = [...(suggestions?.notes ?? []), suggestions?.problem ?? ""].filter(Boolean)
  return (
    <div className="grid gap-4">
      {terminal === false && (
        <Callout tone="warn">
          This dashboard started without an interactive terminal, so it checks Machines but doesn't
          add them. Use <code className="font-mono">ibx machine add NAME</code> in a terminal.
        </Callout>
      )}
      <Panel id="add" title="Add a Machine">
        <form onSubmit={submit}>
          <Field invalid={refused !== ""} className="grid gap-1.5">
            <FieldLabel className="font-medium">SSH name</FieldLabel>
            <div className="flex gap-2">
              <Input
                ref={name}
                id="add-name"
                name="machine"
                required
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
                placeholder="tower"
                className={cn(control, "sm:max-w-xs")}
              />
              <Button
                type="submit"
                id="check-add"
                className={primary}
                disabled={checking !== ""}
                focusableWhenDisabled
              >
                {checking ? "Checking…" : "Check"}
              </Button>
            </div>
            {refused && (
              <FieldError match role="alert" className="text-xs text-destructive">
                {refused}
              </FieldError>
            )}
            <FieldDescription className="text-xs text-muted-foreground">
              A check installs nothing. You see what ibx would install first.
            </FieldDescription>
          </Field>
        </form>
        {suggested.length > 0 && !check && (
          <div className="mt-5 grid gap-1">
            <h3 className="text-xs text-muted-foreground">Found on this computer</h3>
            <ul className="divide-y">
              {suggested.map((s) => (
                <li
                  key={s.name}
                  data-suggested={s.name}
                  className="flex items-center justify-between gap-3 py-2.5"
                >
                  <span className="min-w-0">
                    <span className="block truncate font-medium">{s.name}</span>
                    <span className="block truncate text-xs text-muted-foreground">
                      {s.from.join(", ")}
                      {s.offline && ", offline"}
                    </span>
                  </span>
                  <Button
                    id={`check-${s.name}`}
                    className={smallButton}
                    disabled={checking !== ""}
                    focusableWhenDisabled
                    onClick={() => checkMachine(s.name)}
                  >
                    {checking === s.name ? "Checking…" : "Check"}
                    <span className="sr-only"> {s.name}</span>
                  </Button>
                </li>
              ))}
            </ul>
          </div>
        )}
        {notes.map((note) => (
          <p key={note} className="mt-3 text-xs text-muted-foreground">
            {note}
          </p>
        ))}
      </Panel>
      <p role="status" className="sr-only">
        {check && verdict(check)}
      </p>
      {check && <CheckReport check={check} terminal={terminal} done={done} />}
    </div>
  )
}
