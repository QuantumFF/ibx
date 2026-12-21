import type { Done } from "./api.gen"
import { type Notice, useNotice } from "./notice"

const unanswered =
  "ibx didn't answer. It stops when its last page closes; run ibx dashboard for a new link."

export async function act(path: string, request: unknown): Promise<Notice> {
  try {
    const response = await fetch(path, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(request),
    })
    if (!response.ok) {
      return { text: (await response.text()).trim(), problem: true }
    }
    const done = (await response.json()) as Done
    return { text: done.notice, problem: false }
  } catch {
    return { text: unanswered, problem: true }
  }
}

export function useAct() {
  const say = useNotice()
  return async (path: string, request: unknown) => {
    const notice = await act(path, request)
    say(notice)
    return notice
  }
}
