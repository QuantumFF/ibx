import { useNavigate } from "@tanstack/react-router"
import { MonitorSmartphone } from "lucide-react"
import { type ReactNode, useEffect, useState } from "react"
import { act } from "./act"
import type { Pair as Request } from "./api.gen"
import { sentence } from "./format"
import type { Notice } from "./notice"
import { checkSession, useSession } from "./session"
import { card, Empty, Prose } from "./ui"

function Alone({ title, children }: { title: string; children: ReactNode }) {
  useEffect(() => {
    document.title = `${title} · ibx`
  }, [title])
  return (
    <main className="mx-auto grid min-h-dvh max-w-lg content-center gap-4 px-4 py-8">
      <h1 className="text-center font-mono text-lg font-semibold tracking-tight">ibx</h1>
      <div className={card}>
        <Empty icon={MonitorSmartphone} title={title}>
          {children}
        </Empty>
      </div>
    </main>
  )
}

export function Asking() {
  return (
    <Alone title="Connecting to ibx">
      <p role="status">Waiting for the dashboard to answer.</p>
    </Alone>
  )
}

export function Unpaired({ problem }: { problem?: string }) {
  useEffect(() => {
    const look = () => {
      if (!document.hidden) {
        void checkSession()
      }
    }
    document.addEventListener("visibilitychange", look)
    return () => document.removeEventListener("visibilitychange", look)
  }, [])
  return (
    <Alone title="This browser isn't paired">
      <div data-unpaired className="grid gap-2">
        {problem && (
          <p role="alert" className="text-destructive">
            <Prose text={sentence(problem)} />
          </p>
        )}
        <p>
          Run <code className="font-mono text-foreground">ibx pair</code> in a terminal on the
          computer that runs this dashboard, then open the link it prints here.
        </p>
      </div>
    </Alone>
  )
}

let trade: Promise<Notice> | undefined

function tradeOnce() {
  if (!trade) {
    const request: Request = { code: location.hash.slice(1) }
    history.replaceState(history.state, "", location.pathname)
    trade = act("/api/pair", request)
  }
  return trade
}

export function Pair() {
  const navigate = useNavigate()
  const [problem, setProblem] = useState<string>()
  useEffect(() => {
    let current = true
    void tradeOnce().then(async (notice) => {
      const { state } = await checkSession()
      trade = undefined
      if (!current) {
        return
      }
      if (state === "paired") {
        void navigate({ to: "/", replace: true })
      } else {
        setProblem(notice.text)
      }
    })
    return () => {
      current = false
    }
  }, [navigate])
  return problem === undefined ? <Asking /> : <Unpaired problem={problem} />
}

export function Paired({ children }: { children: ReactNode }) {
  const { state } = useSession()
  return { asking: <Asking />, unpaired: <Unpaired />, paired: children }[state]
}
