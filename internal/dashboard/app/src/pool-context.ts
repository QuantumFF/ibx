import { createContext, useContext } from "react"
import type { Pool } from "./api.gen"
import type { Live } from "./live"

export const PoolContext = createContext<Live<Pool>>({ problem: "", connection: "connecting" })

export function usePool() {
  return useContext(PoolContext)
}

const colours = 8

export function useMachineColour() {
  const names = usePool()
    .data?.machines.map((m) => m.name)
    .toSorted()
  return (name: string) => {
    const at = names?.indexOf(name) ?? -1
    return at < 0 ? "var(--muted-foreground)" : `var(--machine-${(at % colours) + 1})`
  }
}
