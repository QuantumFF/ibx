import { useEffect, useState } from "react"

export type Connection = "connecting" | "on" | "lost"

export type Live<T> = {
  data?: T
  problem: string
  connection: Connection
}

export function useLive<T>(api: string): Live<T> {
  const [live, setLive] = useState<Live<T>>({ problem: "", connection: "connecting" })
  useEffect(() => {
    const events = new EventSource(`/events?${new URLSearchParams({ api })}`)
    events.addEventListener("open", () => setLive((l) => ({ ...l, problem: "", connection: "on" })))
    events.addEventListener("error", () => setLive((l) => ({ ...l, connection: "lost" })))
    events.addEventListener("data", (e) =>
      setLive((l) => ({ ...l, data: JSON.parse(e.data) as T })),
    )
    events.addEventListener("problem", (e) => setLive((l) => ({ ...l, problem: e.data })))
    return () => events.close()
  }, [api])
  return live
}

const said: Record<Connection, string> = {
  connecting: "Connecting",
  on: "Live",
  lost: "Not connected. ibx stops when its last page closes; run ibx dashboard for a new link.",
}

export function LiveState({ connection }: { connection: Connection }) {
  return (
    <p
      id="live-state"
      data-connection={connection}
      className="inline-flex w-fit items-center gap-2 rounded-full border bg-card px-3 py-1 text-sm text-muted-foreground"
    >
      <span
        aria-hidden="true"
        className="size-2 shrink-0 rounded-full bg-muted-foreground data-[on=true]:bg-ok data-[lost=true]:bg-warn"
        data-on={connection === "on"}
        data-lost={connection === "lost"}
      />
      <span>{said[connection]}</span>
    </p>
  )
}
