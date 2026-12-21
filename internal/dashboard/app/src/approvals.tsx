import { Button } from "@ui-sdk/react/button"
import { Checkbox, CheckboxIndicator } from "@ui-sdk/react/checkbox"
import { Field, FieldDescription, FieldLabel } from "@ui-sdk/react/field"
import { Input } from "@ui-sdk/react/input"
import { CheckIcon } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { act, useAct } from "./act"
import type {
  Approval,
  Approve,
  NoSudoPassword,
  PasswordStep,
  SudoPassword,
  Approvals as Waiting,
} from "./api.gen"
import { LiveState, useLive } from "./live"
import { useNotice } from "./notice"
import { useTerminal } from "./terminal"

const button =
  "inline-flex h-9 items-center justify-center rounded-md border bg-input/30 px-4 text-sm font-medium outline-none hover:bg-input/50 focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[busy]:opacity-50"

const primary =
  "inline-flex h-9 items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground outline-none hover:bg-primary/90 focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[busy]:opacity-50"

const input =
  "h-9 w-full min-w-0 rounded-md border border-input bg-input/30 px-3 py-1 text-base outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 md:text-sm"

function PasswordForm({ step }: { step: PasswordStep }) {
  const say = useNotice()
  const password = useRef<HTMLInputElement>(null)
  const [save, setSave] = useState(true)
  useEffect(() => {
    password.current?.focus()
  }, [])
  const use = async () => {
    const request: SudoPassword = {
      machine: step.machine,
      password: password.current?.value ?? "",
      save,
    }
    const notice = await act("/api/approvals/password", request)
    say(notice)
    if (notice.problem && password.current) {
      password.current.value = ""
      password.current.focus()
    }
  }
  const skip = async () => {
    const request: NoSudoPassword = { machine: step.machine }
    say(await act("/api/approvals/password/skip", request))
  }
  const heading = `password-${step.machine}-heading`
  return (
    <section
      data-password
      aria-labelledby={heading}
      className="grid gap-4 rounded-xl border bg-card p-4 lg:p-6"
    >
      <h2 id={heading} className="text-lg font-semibold">
        sudo password on {step.machine}
      </h2>
      <form className="grid gap-4" onSubmit={(e) => e.preventDefault()}>
        <Field className="grid gap-2">
          <FieldLabel className="font-medium">sudo password on {step.machine}</FieldLabel>
          <Input
            ref={password}
            id={`password-${step.machine}`}
            type="password"
            autoComplete="off"
            required
            className={input}
          />
          <FieldDescription className="text-sm text-muted-foreground">
            {step.intro}
          </FieldDescription>
        </Field>
        <Field className="flex w-fit items-center gap-3">
          <Checkbox
            id={`save-${step.machine}`}
            checked={save}
            onCheckedChange={(checked) => setSave(checked === true)}
            className="grid size-4 shrink-0 place-items-center rounded-[4px] border border-input bg-input/30 outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[checked]:border-primary data-[checked]:bg-primary data-[checked]:text-primary-foreground"
          >
            <CheckboxIndicator>
              <CheckIcon aria-hidden="true" className="size-3.5" />
            </CheckboxIndicator>
          </Checkbox>
          <FieldLabel>Save it in my keyring</FieldLabel>
        </Field>
        <p className="flex flex-wrap gap-2">
          <Button id={`use-${step.machine}`} type="submit" className={primary} onClick={use}>
            Use this password
          </Button>
          <Button id={`skip-${step.machine}`} className={button} onClick={skip}>
            Not now
          </Button>
        </p>
      </form>
    </section>
  )
}

function ApprovalCard({ approval, give }: { approval: Approval; give: boolean }) {
  const run = useAct()
  return (
    <li
      data-approval={approval.id}
      className="grid gap-2 rounded-lg border px-4 py-3 [overflow-wrap:anywhere]"
    >
      <h3 className="font-semibold">{approval.summary}</h3>
      <p className="font-mono text-sm text-muted-foreground">{approval.id}</p>
      <pre
        data-detail
        className="overflow-x-auto rounded-md border bg-input/30 p-3 font-mono text-sm whitespace-pre-wrap"
      >
        <code>{approval.detail}</code>
      </pre>
      {give && (
        <p className="mt-2 flex flex-wrap gap-2">
          {approval.choices.map((c) => {
            const request: Approve = { id: approval.id, answer: c.answer }
            return (
              <Button
                key={c.answer}
                id={`approve-${approval.id}-${c.answer}`}
                className={button}
                onClick={() => run("/api/approvals/approve", request)}
              >
                {c.label}
                <span className="sr-only">: {approval.summary}</span>
              </Button>
            )
          })}
        </p>
      )}
    </li>
  )
}

export function Approvals() {
  const live = useLive<Waiting>("/api/approvals")
  const terminal = useTerminal()
  const requests = live.data?.requests ?? []
  return (
    <div className="grid gap-5">
      <LiveState connection={live.connection} />
      {terminal === false && (
        <p>
          This dashboard started without an interactive terminal, so it only lists what waits. To
          approve here, start <code>ibx dashboard</code> in an interactive terminal, or approve with{" "}
          <code>ibx approve NAME</code> in one.
        </p>
      )}
      {live.problem && <p role="alert">ibx couldn't list what waits: {live.problem}</p>}
      {terminal &&
        live.data?.passwords.map((step) => <PasswordForm key={step.machine} step={step} />)}
      <section aria-labelledby="waiting-heading" className="grid gap-3">
        <h2 id="waiting-heading" className="text-lg font-semibold">
          Waiting for approval
        </h2>
        {live.data && requests.length === 0 && <p>Nothing waits for approval.</p>}
        {requests.length > 0 && (
          <>
            <p>
              Each shows the exact text that runs once you approve it. To refuse one, leave it: it
              keeps waiting, and nothing that needs it runs.
            </p>
            <ul className="grid gap-3">
              {requests.map((a) => (
                <ApprovalCard key={a.id} approval={a} give={terminal === true} />
              ))}
            </ul>
          </>
        )}
      </section>
    </div>
  )
}
