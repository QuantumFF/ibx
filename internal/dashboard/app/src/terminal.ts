import { useEffect, useState } from "react"
import type { Dashboard } from "./api.gen"

let started: Promise<Dashboard> | undefined

function dashboard() {
  started ??= fetch("/api/dashboard").then((response) => {
    if (!response.ok) {
      throw new Error(response.statusText)
    }
    return response.json() as Promise<Dashboard>
  })
  started.catch(() => {
    started = undefined
  })
  return started
}

export function useTerminal() {
  const [terminal, setTerminal] = useState<boolean>()
  useEffect(() => {
    let current = true
    dashboard()
      .then((d) => current && setTerminal(d.terminal))
      .catch(() => {})
    return () => {
      current = false
    }
  }, [])
  return terminal
}
