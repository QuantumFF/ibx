import { Button } from "@ui-sdk/react/button"
import { Checkbox, CheckboxIndicator } from "@ui-sdk/react/checkbox"
import { Field, FieldDescription, FieldError, FieldLabel } from "@ui-sdk/react/field"
import { Input } from "@ui-sdk/react/input"
import { CheckIcon, FileCog, KeyRound, ShieldCheck, SquareTerminal } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { useAct, useFormAct } from "./act"
import type {
  Approval,
  Approve,
  NoSudoPassword,
  PasswordStep,
  SudoPassword,
  Approvals as Waiting,
} from "./api.gen"
import { cn } from "./cn"
import { button, control, primary } from "./controls"
import { InfoTip } from "./info"
import { useLive } from "./live"
import { useTerminal } from "./terminal"
import { Callout, card, Empty, Loading, MachineName, PageHead, Path } from "./ui"

function PasswordForm({ step }: { step: PasswordStep }) {
  const act = useFormAct()
  const password = useRef<HTMLInputElement>(null)
  const [save, setSave] = useState(true)
  const [refused, setRefused] = useState("")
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
    setRefused(notice.problem ? notice.text : "")
    if (notice.problem && password.current) {
      password.current.value = ""
      password.current.focus()
    }
  }
  const skip = async () => {
    const request: NoSudoPassword = { machine: step.machine }
    await act("/api/approvals/password/skip", request)
  }
  const heading = `password-${step.machine}-heading`
  return (
    <section
      data-password
      aria-labelledby={heading}
      className={cn(card, "grid gap-4 border-busy/50 p-4 lg:p-5")}
    >
      <h2 id={heading} className="flex items-center gap-2 text-[0.9375rem] font-semibold">
        <KeyRound aria-hidden="true" className="size-4 text-busy" />
        sudo password on {step.machine}
      </h2>
      <form className="grid max-w-xl gap-4" onSubmit={(e) => e.preventDefault()}>
        <Field invalid={refused !== ""} className="grid gap-1.5">
          <FieldLabel className="font-medium">Password</FieldLabel>
          <Input
            ref={password}
            id={`password-${step.machine}`}
            type="password"
            autoComplete="off"
            required
            className={control}
          />
          {refused && (
            <FieldError match role="alert" className="text-destructive">
              {refused}
            </FieldError>
          )}
          <FieldDescription className="text-xs text-muted-foreground">
            {step.intro}
          </FieldDescription>
        </Field>
        <Field className="flex w-fit items-center gap-3">
          <Checkbox
            id={`save-${step.machine}`}
            checked={save}
            onCheckedChange={(checked) => setSave(checked === true)}
            className="grid size-4 shrink-0 place-items-center rounded-[4px] border border-input bg-control/30 outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring data-[checked]:border-primary data-[checked]:bg-primary data-[checked]:text-primary-foreground"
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
  const sudo = approval.id.startsWith("sudo-")
  const Icon = sudo ? SquareTerminal : FileCog
  return (
    <li data-approval={approval.id} className={cn(card, "overflow-hidden")}>
      <div className="flex items-start gap-3 p-4 lg:px-5">
        <span className="grid size-9 shrink-0 place-items-center rounded-lg border border-warn/45 bg-warn/10 text-warn">
          <Icon aria-hidden="true" className="size-4.5" />
        </span>
        <div className="grid min-w-0 gap-1.5 [overflow-wrap:anywhere]">
          <h2 className="font-semibold">
            {approval.summary.charAt(0).toUpperCase() + approval.summary.slice(1)}
          </h2>
          {approval.file && (
            <p className="text-xs text-muted-foreground" title={approval.file}>
              <Path path={approval.file} />
            </p>
          )}
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
            {approval.machine && <MachineName name={approval.machine} />}
            <span className="font-mono text-muted-foreground">{approval.id}</span>
          </div>
        </div>
      </div>
      <pre
        data-detail
        className="max-h-96 overflow-auto border-y bg-background px-4 py-3 font-mono text-[0.8125rem] leading-relaxed whitespace-pre-wrap [overflow-wrap:anywhere] lg:px-5"
      >
        <code>{approval.detail}</code>
      </pre>
      {give && (
        <p className="flex flex-wrap gap-2 p-4 lg:px-5">
          {approval.choices.map((c, i) => {
            const request: Approve = { id: approval.id, answer: c.answer }
            return (
              <Button
                key={c.answer}
                id={`approve-${approval.id}-${c.answer}`}
                className={cn(i === 0 ? primary : button, "max-sm:w-full")}
                onClick={() => run("/api/approvals/approve", request)}
              >
                {i === 0 && approval.machine && approval.choices.length > 1
                  ? `Approve on ${approval.machine}`
                  : c.label}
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
  const agents = terminal === false
  return (
    <>
      <PageHead
        title={
          <span id="waiting-heading" className="inline-flex items-center gap-2">
            Approvals
            {!agents && (
              <InfoTip id="about-approvals" name="Approvals">
                What you approve is exactly the text shown. To refuse one, leave it: it keeps
                waiting, and nothing that needs it runs.
              </InfoTip>
            )}
          </span>
        }
      />
      <div className="grid gap-4">
        {agents && (
          <Callout tone="warn">
            This dashboard started without an interactive terminal, so it only lists what waits.
            Approve with <code className="font-mono">ibx approve NAME</code> in a terminal, or start{" "}
            <code className="font-mono">ibx dashboard</code> in one.
          </Callout>
        )}
        {live.problem && (
          <Callout tone="bad" alert>
            <strong className="font-semibold">ibx couldn't list what waits.</strong> {live.problem}
          </Callout>
        )}
        {!live.data && !live.problem && <Loading what="the approvals" />}
        {terminal &&
          live.data?.passwords.map((step) => <PasswordForm key={step.machine} step={step} />)}
        {live.data && !live.problem && requests.length === 0 && (
          <section aria-label="Waiting for approval" className={card}>
            <Empty icon={ShieldCheck} title="Nothing waits for approval">
              sudo commands and changed Project settings show up here.
            </Empty>
          </section>
        )}
        {requests.length > 0 && (
          <ul className="grid gap-4">
            {requests.map((a) => (
              <ApprovalCard key={a.id} approval={a} give={terminal === true} />
            ))}
          </ul>
        )}
      </div>
    </>
  )
}
