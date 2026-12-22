import { Button } from "@ui-sdk/react/button"
import { X } from "lucide-react"
import { createContext, useContext, useEffect } from "react"
import { iconButton } from "./controls"

export type Notice = { text: string; problem: boolean }

export const NoticeContext = createContext<(notice?: Notice) => void>(() => {})

export function useNotice() {
  return useContext(NoticeContext)
}

const shownFor = 12_000

export function StatusLine({ notice, dismiss }: { notice?: Notice; dismiss: () => void }) {
  useEffect(() => {
    if (!notice || notice.problem) {
      return
    }
    const timer = setTimeout(dismiss, shownFor)
    return () => clearTimeout(timer)
  }, [notice, dismiss])
  return (
    <div
      data-shown={notice !== undefined}
      data-problem={notice?.problem ?? false}
      className="fixed inset-x-3 top-1 z-50 mx-auto flex w-fit max-w-xl items-center gap-2 lg:top-3 rounded-xl [overflow-wrap:anywhere] data-[shown=true]:border data-[shown=true]:bg-popover data-[shown=true]:py-0.5 lg:data-[shown=true]:py-2 data-[shown=true]:pr-2 data-[shown=true]:pl-4 data-[shown=true]:shadow-2xl data-[problem=false]:border-busy/50 data-[problem=true]:border-destructive"
    >
      <p
        id="notice"
        role={notice?.problem ? "alert" : "status"}
        tabIndex={-1}
        className="max-h-60 overflow-y-auto py-1 outline-none empty:p-0"
      >
        {notice?.text}
      </p>
      {notice && (
        <Button id="dismiss-notice" aria-label="Dismiss" className={iconButton} onClick={dismiss}>
          <X aria-hidden="true" />
        </Button>
      )}
    </div>
  )
}
