import type { Done } from "./api.gen"
import { type Notice, useNotice } from "./notice"

const unanswered =
  "ibx didn't answer. It stops when its last page closes; run ibx dashboard for a new link."

export type Answer<T> = { answer: T; problem?: undefined } | { answer?: undefined; problem: Notice }

export async function ask<T>(path: string, request: unknown): Promise<Answer<T>> {
  try {
    const response = await fetch(path, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(request),
    })
    if (!response.ok) {
      return { problem: { text: (await response.text()).trim(), problem: true } }
    }
    return { answer: (await response.json()) as T }
  } catch {
    return { problem: { text: unanswered, problem: true } }
  }
}

export async function act(path: string, request: unknown): Promise<Notice> {
  const done = await ask<Done>(path, request)
  return done.problem ?? { text: done.answer.notice, problem: false }
}

export function useAct() {
  const say = useNotice()
  return async (path: string, request: unknown) => {
    const notice = await act(path, request)
    say(notice)
    return notice
  }
}

export function useFormAct() {
  const say = useNotice()
  return async (path: string, request: unknown) => {
    const notice = await act(path, request)
    say(notice.problem ? undefined : notice)
    return notice
  }
}
