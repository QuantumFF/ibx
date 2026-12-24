import { Link } from "@tanstack/react-router"
import { Popover, PopoverContent, PopoverTitle, PopoverTrigger } from "@ui-sdk/react/popover"
import { Bell, ChevronRight, CircleAlert, CloudOff, Info, TriangleAlert } from "lucide-react"
import { createContext, type ReactNode, useContext, useEffect, useState } from "react"
import type { Pool } from "./api.gen"
import { cn } from "./cn"
import { iconButton } from "./controls"
import { clock, count, sentence } from "./format"
import type { Live } from "./live"
import { fullness } from "./meter"
import type { Notice } from "./notice"
import { card, Empty, Reason } from "./ui"

type Target =
  { to: "/approvals"; search?: undefined } | { to: "/machines"; search: { machine: string } }

export type Alert = {
  id: string
  tone: "bad" | "warn" | "info"
  title: string
  detail?: string
  target?: Target
  press?: () => void
}

export type Past = Notice & { at: number }

const icons = { bad: CircleAlert, warn: TriangleAlert, info: Info }
const inks = { bad: "text-destructive", warn: "text-warn", info: "text-muted-foreground" }

function lineAbout(machine: string, errors: string) {
  const line = errors.split(/\n|; /).find((each) => each.startsWith(`${machine}: `))
  return line?.slice(machine.length + 2).replace(/^ssh: connect to host \S+ port \d+: /, "")
}

export function poolAlerts({ data: pool, problem, connection }: Live<Pool>): Alert[] {
  const alerts: Alert[] = []
  if (connection === "lost") {
    alerts.push({
      id: "connection",
      tone: "bad",
      title: "This page is out of date",
      detail:
        "The dashboard stopped answering, and this page keeps trying. In a terminal, `ibx service status` says whether it runs.",
    })
  }
  if (problem) {
    alerts.push({
      id: "read-the Pool",
      tone: "bad",
      title: "ibx couldn't read the Pool",
      detail: problem,
    })
  }
  if (!pool) {
    return alerts
  }
  if (pool.approvals > 0) {
    alerts.push({
      id: `approvals-${pool.approvals}`,
      tone: "warn",
      title: `${count(pool.approvals, "approval waits", "approvals wait")} for you`,
      target: { to: "/approvals" },
    })
  }
  if (pool.approvals_error) {
    alerts.push({
      id: "approvals",
      tone: "bad",
      title: "ibx couldn't read the approvals",
      detail: pool.approvals_error,
    })
  }
  const silent = pool.machines.filter((m) => !m.reached)
  for (const m of silent) {
    alerts.push({
      id: `silent-${m.name}`,
      tone: "bad",
      title: `${m.name} is unavailable`,
      detail: lineAbout(m.name, pool.queue_error),
      target: { to: "/machines", search: { machine: m.name } },
    })
  }
  if (pool.queue_error && silent.length === 0) {
    alerts.push({
      id: "queue",
      tone: "bad",
      title: "Not every Machine answered",
      detail: pool.queue_error,
    })
  }
  if (pool.machines.length > 0 && pool.taking === 0) {
    alerts.push({ id: "full", tone: "warn", title: "No Machine has room for a new Run" })
  }
  for (const { name, report } of pool.machines) {
    if (report && fullness(report.disk_percent) !== "fine") {
      alerts.push({
        id: `storage-${name}`,
        tone: fullness(report.disk_percent) === "bad" ? "bad" : "warn",
        title: `${name}'s storage is ${report.disk_percent}% full`,
        detail: "From 90%, ibx deletes the oldest Mirrors there.",
        target: { to: "/machines", search: { machine: name } },
      })
    }
  }
  return alerts
}

export function updateAlerts(updated: boolean): Alert[] {
  if (!updated) {
    return []
  }
  return [
    {
      id: "updated",
      tone: "info",
      title: "ibx was updated while this page was open",
      detail: "Press here to reload the page and use the new build.",
      press: () => location.reload(),
    },
  ]
}

const weight = { bad: 0, warn: 1, info: 2 }

export function gathered(alerts: Alert[]) {
  const each = new Map(alerts.map((a) => [a.id, a]))
  return [...each.values()].sort((a, b) => weight[a.tone] - weight[b.tone])
}

export const RaiseContext = createContext<(id: string, alert?: Alert) => void>(() => {})

export function Trouble({ what, live }: { what: string; live: Live<unknown> }) {
  const raise = useContext(RaiseContext)
  const { problem } = live
  const id = `read-${what}`
  useEffect(() => {
    raise(
      id,
      problem
        ? { id, tone: "bad", title: `ibx couldn't read ${what}`, detail: problem }
        : undefined,
    )
    return () => raise(id)
  }, [raise, id, what, problem])
  if (!problem || live.data) {
    return null
  }
  return (
    <section role="alert" className={card}>
      <Empty icon={CloudOff} title={`ibx couldn't read ${what}`}>
        <Reason text={problem} /> This page keeps trying.
      </Empty>
    </section>
  )
}

const pressable =
  "outline-none hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring focus-visible:ring-inset"

const line = "grid grid-cols-[auto_minmax(0,1fr)_auto] items-start gap-3 px-4 py-3"

function Item({ alert, close }: { alert: Alert; close: () => void }) {
  const Icon = icons[alert.tone]
  const inside: ReactNode = (
    <>
      <Icon aria-hidden="true" className={cn("mt-0.5 size-4", inks[alert.tone])} />
      <span className="grid min-w-0 gap-0.5 [overflow-wrap:anywhere]">
        <span className="font-medium">{alert.title}</span>
        {alert.detail && (
          <span className="text-xs text-muted-foreground">
            <Reason text={alert.detail} />
          </span>
        )}
      </span>
      {alert.target && (
        <ChevronRight aria-hidden="true" className="mt-0.5 size-4 text-muted-foreground" />
      )}
    </>
  )
  return (
    <li data-alert={alert.id}>
      {alert.target ? (
        <Link {...alert.target} onClick={close} className={cn(line, pressable)}>
          {inside}
        </Link>
      ) : alert.press ? (
        <button
          type="button"
          onClick={alert.press}
          className={cn(line, pressable, "w-full text-left")}
        >
          {inside}
        </button>
      ) : (
        <div className={line}>{inside}</div>
      )}
    </li>
  )
}

export function Tray({
  alerts,
  past,
  className,
}: {
  alerts: Alert[]
  past: Past[]
  className?: string
}) {
  const [open, setOpen] = useState(false)
  const [seen, setSeen] = useState<string[]>([])
  const fresh = alerts.filter((a) => !seen.includes(a.id))
  const worst = fresh.some((a) => a.tone === "bad") ? "bad" : "warn"
  const show = (wanted: boolean) => {
    setOpen(wanted)
    setSeen(alerts.map((a) => a.id))
  }
  return (
    <Popover open={open} onOpenChange={show}>
      <PopoverTrigger
        id="alerts"
        aria-label={alerts.length > 0 ? `${count(alerts.length, "alert", "alerts")}` : "No alerts"}
        className={cn(iconButton, "data-open:bg-accent data-open:text-foreground", className)}
      >
        <Bell aria-hidden="true" />
        {alerts.length > 0 && (
          <span
            aria-hidden="true"
            className={cn(
              "absolute -top-0.5 -right-0.5 min-w-4 rounded-full px-1 text-center text-[0.625rem] leading-4 font-semibold tabular-nums ring-2 ring-background",
              fresh.length === 0
                ? "bg-secondary text-foreground"
                : worst === "bad"
                  ? "bg-destructive text-background"
                  : "bg-warn text-background",
            )}
          >
            {alerts.length}
          </span>
        )}
      </PopoverTrigger>
      <PopoverContent
        align="start"
        collisionPadding={12}
        className="z-40 flex max-h-[min(36rem,calc(100dvh-6rem))] w-[min(24rem,calc(100vw-1.5rem))] flex-col overflow-hidden rounded-xl border bg-popover shadow-2xl outline-none"
      >
        <PopoverTitle className="px-4 pt-3.5 pb-2 text-[0.9375rem] font-semibold">
          Alerts
        </PopoverTitle>
        <div className="min-h-0 overflow-y-auto">
          {alerts.length === 0 ? (
            <p className="px-4 pb-4 text-muted-foreground">Nothing needs you.</p>
          ) : (
            <ul className="divide-y border-t">
              {alerts.map((a) => (
                <Item key={a.id} alert={a} close={() => setOpen(false)} />
              ))}
            </ul>
          )}
          {past.length > 0 && (
            <section aria-labelledby="past-heading" className="border-t px-4 py-3">
              <h3 id="past-heading" className="mb-1.5 text-xs text-muted-foreground">
                What you did
              </h3>
              <ul className="grid gap-1.5 text-xs">
                {past.map((p) => (
                  <li
                    key={p.at}
                    className="grid grid-cols-[minmax(0,1fr)_auto] gap-3 [overflow-wrap:anywhere]"
                  >
                    <span className={p.problem ? "text-destructive" : undefined}>
                      {sentence(p.text)}
                    </span>
                    <span className="text-muted-foreground tabular-nums">{clock(p.at)}</span>
                  </li>
                ))}
              </ul>
            </section>
          )}
        </div>
      </PopoverContent>
      <span role="status" className="sr-only">
        {fresh.map((a) => a.title).join(". ")}
      </span>
    </Popover>
  )
}
