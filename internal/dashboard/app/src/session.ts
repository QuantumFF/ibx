import { useEffect, useSyncExternalStore } from "react"
import type { Dashboard } from "./api.gen"

export type Session = {
  state: "asking" | "paired" | "unpaired"
  device?: string
  version?: string
  updated: boolean
}

const retryAfter = 2_000

let session: Session = { state: "asking", updated: false }
const followers = new Set<() => void>()

function become(next: Session) {
  session = next
  for (const follow of followers) {
    follow()
  }
}

function follow(changed: () => void) {
  followers.add(changed)
  return () => followers.delete(changed)
}

export async function checkSession(): Promise<Session> {
  try {
    const response = await fetch("/api/dashboard")
    if (response.status === 401) {
      become({ ...session, state: "unpaired" })
    } else if (response.ok) {
      const { device, version } = (await response.json()) as Dashboard
      const first = session.version ?? version
      become({ state: "paired", device, version: first, updated: version !== first })
    }
  } catch {}
  return session
}

export function useSession() {
  const now = useSyncExternalStore(follow, () => session)
  const asking = now.state === "asking"
  useEffect(() => {
    if (!asking) {
      return
    }
    void checkSession()
    const timer = setInterval(checkSession, retryAfter)
    return () => clearInterval(timer)
  }, [asking])
  return now
}
