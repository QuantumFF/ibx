import { useEffect, useState } from "react"

export type Connection = "connecting" | "on" | "lost"

export type Live<T> = {
  data?: T
  problem: string
  connection: Connection
}

function useVisible() {
  const [visible, setVisible] = useState(() => !document.hidden)
  useEffect(() => {
    const follow = () => setVisible(!document.hidden)
    document.addEventListener("visibilitychange", follow)
    return () => document.removeEventListener("visibilitychange", follow)
  }, [])
  return visible
}

export function useLive<T>(api: string, open = true): Live<T> {
  const [live, setLive] = useState<Live<T>>({ problem: "", connection: "connecting" })
  useEffect(() => {
    if (!open) {
      return
    }
    const events = new EventSource(`/events?${new URLSearchParams({ api })}`)
    events.addEventListener("open", () => setLive((l) => ({ ...l, problem: "", connection: "on" })))
    events.addEventListener("error", () => setLive((l) => ({ ...l, connection: "lost" })))
    events.addEventListener("data", (e) =>
      setLive((l) => ({ ...l, data: JSON.parse(e.data) as T })),
    )
    events.addEventListener("problem", (e) => setLive((l) => ({ ...l, problem: e.data })))
    return () => events.close()
  }, [api, open])
  return live
}

export function useLiveWhileVisible<T>(api: string) {
  return useLive<T>(api, useVisible())
}
