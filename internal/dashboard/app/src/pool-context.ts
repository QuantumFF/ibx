import { createContext, useContext } from "react"
import type { Pool } from "./api.gen"
import type { Live } from "./live"

export const PoolContext = createContext<Live<Pool>>({ problem: "", connection: "connecting" })

export function usePool() {
  return useContext(PoolContext)
}
