import { useEffect, useSyncExternalStore } from "react"
import type { Dashboard } from "./api.gen"

export type Pairing = {
  state: "asking" | "paired" | "unpaired"
  device?: string
  version?: string
  updated: boolean
}

const retryAfter = 2_000

let pairing: Pairing = { state: "asking", updated: false }
const followers = new Set<() => void>()

function become(next: Pairing) {
  pairing = next
  for (const follow of followers) {
    follow()
  }
}

function follow(changed: () => void) {
  followers.add(changed)
  return () => followers.delete(changed)
}

export async function checkPairing(): Promise<Pairing> {
  try {
    const response = await fetch("/api/dashboard")
    if (response.status === 401) {
      become({ ...pairing, state: "unpaired" })
    } else if (response.ok) {
      const { device, version } = (await response.json()) as Dashboard
      const first = pairing.version ?? version
      become({ state: "paired", device, version: first, updated: version !== first })
    }
  } catch {}
  return pairing
}

export function usePairing() {
  const now = useSyncExternalStore(follow, () => pairing)
  const asking = now.state === "asking"
  useEffect(() => {
    if (!asking) {
      return
    }
    void checkPairing()
    const timer = setInterval(checkPairing, retryAfter)
    return () => clearInterval(timer)
  }, [asking])
  return now
}
