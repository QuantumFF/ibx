import { useNavigate } from "@tanstack/react-router"
import { MonitorSmartphone } from "lucide-react"
import { type ReactNode, useEffect, useState } from "react"
import { act } from "./act"
import type { Pair as Request } from "./api.gen"
import { sentence } from "./format"
import type { Notice } from "./notice"
import { checkPairing, usePairing } from "./pairing"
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

const onThisComputer = location.hostname.endsWith(".localhost")

export function Unpaired({ problem }: { problem?: string }) {
  useEffect(() => {
    const look = () => {
      if (!document.hidden) {
        void checkPairing()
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
          Run{" "}
          <code className="font-mono text-foreground">
            {onThisComputer ? "ibx dashboard" : "ibx pair"}
          </code>{" "}
          in a terminal on the computer that runs this dashboard, then open the link it prints in
          this browser.
        </p>
      </div>
    </Alone>
  )
}

const confirmations = 30
const confirmEvery = 1_000

async function trade(code: string): Promise<Notice> {
  const request: Request = { code }
  const notice = await act("/api/pair", request)
  let { state } = await checkPairing()
  for (let i = 0; !notice.problem && state !== "paired" && i < confirmations; i++) {
    await new Promise((resolve) => setTimeout(resolve, confirmEvery))
    state = (await checkPairing()).state
  }
  return notice
}

export function Pair() {
  const navigate = useNavigate()
  const { state } = usePairing()
  const [trading, setTrading] = useState(true)
  const [problem, setProblem] = useState<string>()
  useEffect(() => {
    let latest = 0
    const start = async () => {
      const code = location.hash.slice(1)
      latest++
      const mine = latest
      setTrading(true)
      history.replaceState(history.state, "", location.pathname)
      const notice = code ? await trade(code) : undefined
      if (mine === latest) {
        setProblem(notice?.problem ? notice.text : undefined)
        setTrading(false)
      }
    }
    void start()
    const again = () => {
      if (location.hash.length > 1) {
        void start()
      }
    }
    window.addEventListener("hashchange", again)
    return () => {
      latest = -1
      window.removeEventListener("hashchange", again)
    }
  }, [])
  const paired = !trading && state === "paired"
  useEffect(() => {
    if (paired) {
      void navigate({ to: "/", replace: true })
    }
  }, [paired, navigate])
  return !trading && state === "unpaired" ? <Unpaired problem={problem} /> : <Asking />
}

export function Paired({ children }: { children: ReactNode }) {
  const { state } = usePairing()
  return { asking: <Asking />, unpaired: <Unpaired />, paired: children }[state]
}
