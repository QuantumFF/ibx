import { useEffect, useState } from "react"
import type { Terminal } from "./api.gen"

let asked: Promise<boolean> | undefined

function ask() {
  asked ??= fetch("/api/terminal")
    .then((r) => (r.ok ? (r.json() as Promise<Terminal>) : { started: false }))
    .then((t) => t.started)
    .catch(() => false)
  return asked
}

export function useTerminal() {
  const [started, setStarted] = useState<boolean>()
  useEffect(() => {
    let current = true
    ask().then((s) => {
      if (current) setStarted(s)
    })
    return () => {
      current = false
    }
  }, [])
  return started
}
