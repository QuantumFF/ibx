import { Button } from "@ui-sdk/react/button"
import { Input } from "@ui-sdk/react/input"
import { ShieldCheck } from "lucide-react"
import { type ReactNode, useEffect, useRef, useState } from "react"
import { useAct, useFormAct } from "./act"
import { Trouble } from "./alerts"
import type {
  Approval,
  Approve,
  NoSudoPassword,
  PasswordStep,
  SudoPassword,
  Approvals as Waiting,
} from "./api.gen"
import { cn } from "./cn"
import { button, control, footer, primary, Toggle } from "./controls"
import { sentence } from "./format"
import { InfoTip } from "./info"
import { useLive } from "./live"
import { SettingRow } from "./rows"
import { useTerminal } from "./terminal"
import { Aside, bar, card, code, Empty, Loading, PageHead, Path } from "./ui"

function Ask({ id, title, children }: { id?: string; title: string; children: ReactNode }) {
  return (
    <div className={cn(bar, "grid gap-0.5 [overflow-wrap:anywhere]")}>
      <h2 id={id} className="text-[0.9375rem] font-semibold">
        {title}
      </h2>
      <p className="text-xs text-muted-foreground">{children}</p>
    </div>
  )
}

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
    <section data-password aria-labelledby={heading} className={cn(card, "overflow-hidden")}>
      <Ask id={heading} title={`sudo password on ${step.machine}`}>
        {step.title}
      </Ask>
      <pre className={cn(code, "border-y")}>
        <code>{step.command.trimEnd()}</code>
      </pre>
      <form onSubmit={(e) => e.preventDefault()}>
        <div className="divide-y px-4 lg:px-5">
          <SettingRow label="Password" problem={refused && sentence(refused)}>
            <Input
              ref={password}
              id={`password-${step.machine}`}
              type="password"
              autoComplete="off"
              required
              className={cn(control, "sm:w-64")}
            />
          </SettingRow>
          <SettingRow
            small
            label="Save it in my keyring"
            help={step.intro.replace(/^sudo on \S+ needs a password\. /, "")}
          >
            <Toggle id={`save-${step.machine}`} on={save} onChange={setSave} />
          </SettingRow>
        </div>
        <p className={cn(footer, bar, "border-t")}>
          <Button id={`skip-${step.machine}`} className={button} onClick={skip}>
            Not now
          </Button>
          <Button id={`use-${step.machine}`} type="submit" className={primary} onClick={use}>
            Use this password
          </Button>
        </p>
      </form>
    </section>
  )
}

function ApprovalCard({ approval, give }: { approval: Approval; give: boolean }) {
  const run = useAct()
  return (
    <li data-approval={approval.id} className={cn(card, "overflow-hidden")}>
      <Ask title={approval.title}>
        {approval.file ? (
          <span title={approval.file}>
            <Path path={approval.file} />
          </span>
        ) : (
          approval.machine && `on ${approval.machine}`
        )}
      </Ask>
      <pre data-detail className={cn(code, "max-h-96 overflow-auto border-y")}>
        <code>{approval.detail}</code>
      </pre>
      {!give && (
        <p className={cn(bar, "text-muted-foreground")}>
          In a terminal, run{" "}
          <code className="font-mono text-foreground">ibx approve {approval.id}</code>
        </p>
      )}
      {give && (
        <p className={cn(bar, "flex flex-wrap gap-2 sm:flex-row-reverse")}>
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
                <span className="sr-only">: {approval.title}</span>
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
          <Aside>
            This dashboard started without an interactive terminal, so it only lists what waits.
          </Aside>
        )}
        <Trouble what="the approvals" live={live} />
        {!live.data && !live.problem && <Loading what="the approvals" />}
        {terminal &&
          live.data?.passwords.map((step) => <PasswordForm key={step.machine} step={step} />)}
        {live.data && requests.length === 0 && (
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
