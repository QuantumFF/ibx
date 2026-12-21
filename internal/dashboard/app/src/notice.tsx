import { createContext, useContext } from "react"

export type Notice = { text: string; problem: boolean }

export const NoticeContext = createContext<(notice: Notice) => void>(() => {})

export function useNotice() {
  return useContext(NoticeContext)
}

export function StatusLine({ notice }: { notice?: Notice }) {
  return (
    <p
      id="notice"
      role={notice?.problem ? "alert" : "status"}
      tabIndex={-1}
      data-problem={notice?.problem ?? false}
      className="mb-5 rounded-xl border border-busy/35 bg-busy/8 px-4 py-3 empty:m-0 empty:border-0 empty:p-0 data-[problem=true]:border-destructive/45 data-[problem=true]:bg-destructive/10"
    >
      {notice?.text}
    </p>
  )
}
