import { useEffect, useState } from "react"
import { checkPairing } from "./pairing"

const reconnectAfter = 3_000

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
    let events: EventSource
    let again: ReturnType<typeof setTimeout> | undefined
    let interrupted = false
    const connect = () => {
      const stream = new EventSource(`/events?${new URLSearchParams({ api })}`)
      stream.addEventListener("open", () => {
        setLive((l) => ({ ...l, problem: "", connection: "on" }))
        if (interrupted) {
          interrupted = false
          void checkPairing()
        }
      })
      stream.addEventListener("error", () => {
        interrupted = true
        setLive((l) => ({ ...l, connection: "lost" }))
        if (stream.readyState === EventSource.CLOSED) {
          void checkPairing()
          again = setTimeout(connect, reconnectAfter)
        }
      })
      stream.addEventListener("data", (e) =>
        setLive((l) => ({ ...l, data: JSON.parse(e.data) as T })),
      )
      stream.addEventListener("problem", (e) => setLive((l) => ({ ...l, problem: e.data })))
      events = stream
    }
    connect()
    return () => {
      clearTimeout(again)
      events.close()
    }
  }, [api, open])
  return live
}

export function useLiveWhileVisible<T>(api: string) {
  return useLive<T>(api, useVisible())
}
