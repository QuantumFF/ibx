import { Link, Outlet, useRouterState } from "@tanstack/react-router"
import { Menu, MenuContent, MenuItem, MenuTrigger } from "@ui-sdk/react/menu"
import { Ellipsis } from "lucide-react"
import { useCallback, useEffect, useState } from "react"
import {
  type Alert,
  gathered,
  type Past,
  poolAlerts,
  RaiseContext,
  Tray,
  updateAlerts,
} from "./alerts"
import type { Pool } from "./api.gen"
import { cn } from "./cn"
import { count } from "./format"
import { type Live, useLiveWhileVisible } from "./live"
import { type Notice, NoticeContext, StatusLine } from "./notice"
import { type Page, pageAt, pages } from "./pages"
import { PoolContext } from "./pool-context"
import { useSession } from "./session"

const tab =
  "relative flex min-w-0 flex-col items-center gap-1 rounded-lg px-1 py-1.5 text-[0.6875rem] text-muted-foreground outline-none hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring data-[here=true]:text-foreground lg:flex-row lg:gap-3 lg:px-3 lg:py-2 lg:text-sm lg:hover:bg-accent/60 lg:data-[here=true]:bg-accent lg:data-[here=true]:font-medium [&>svg]:size-5 [&>svg]:shrink-0 lg:[&>svg]:size-4"

function Waiting({ n, what, urgent }: { n: number; what: string; urgent: boolean }) {
  if (n === 0) {
    return null
  }
  return (
    <span
      className={cn(
        "absolute top-0.5 left-1/2 ml-1.5 min-w-4 rounded-full px-1 text-center text-[0.625rem] leading-4 font-semibold tabular-nums lg:static lg:ml-auto lg:px-1.5 lg:text-xs lg:leading-5",
        urgent ? "bg-warn/15 text-warn max-lg:bg-secondary" : "bg-secondary text-foreground",
      )}
    >
      {n}
      <span className="sr-only"> {what}</span>
    </span>
  )
}

function NavItem({ page, here, pool }: { page: Page; here: boolean; pool?: Pool }) {
  const Icon = page.icon
  return (
    <Link to={page.path} data-here={here} className={tab}>
      <Icon aria-hidden="true" />
      <span>{page.title}</span>
      {page.path === "/queue" && <Waiting n={pool?.waiting ?? 0} what="waiting" urgent={false} />}
      {page.path === "/approvals" && <Waiting n={pool?.approvals ?? 0} what="waiting" urgent />}
    </Link>
  )
}

function More({ here }: { here?: Page }) {
  return (
    <Menu>
      <MenuTrigger id="more-pages" data-here={here?.setup ?? false} className={cn(tab, "w-full")}>
        <Ellipsis aria-hidden="true" />
        More
      </MenuTrigger>
      <MenuContent
        side="top"
        align="end"
        className="z-40 grid min-w-44 rounded-lg border bg-popover p-1 shadow-xl outline-none"
      >
        {pages
          .filter((p) => p.setup)
          .map((p) => (
            <MenuItem
              key={p.path}
              value={p.path}
              render={<Link to={p.path} />}
              className="flex items-center gap-3 rounded-md px-3 py-2.5 outline-none data-highlighted:bg-accent [&>svg]:size-4"
            >
              <p.icon aria-hidden="true" />
              {p.title}
            </MenuItem>
          ))}
      </MenuContent>
    </Menu>
  )
}

function LiveState({ pool }: { pool: Live<Pool> }) {
  const unread = pool.connection === "on" && pool.problem !== "" && !pool.data
  const said = unread
    ? "Can't read the Pool"
    : { connecting: "Connecting", on: "Live", lost: "Not connected" }[pool.connection]
  return (
    <p
      id="live-state"
      data-connection={pool.connection}
      className="flex items-center gap-2 text-xs text-muted-foreground"
    >
      <span
        aria-hidden="true"
        className={cn(
          "size-1.5 rounded-full",
          unread
            ? "bg-destructive"
            : { connecting: "bg-muted-foreground", on: "bg-ok", lost: "bg-destructive" }[
                pool.connection
              ],
        )}
      />
      {said}
    </p>
  )
}

function PoolState({ pool }: { pool: Live<Pool> }) {
  const p = pool.data
  return (
    <div className="ml-auto flex items-center gap-3 lg:mt-auto lg:ml-0 lg:grid lg:gap-2 lg:px-3 lg:pt-4 lg:pb-1">
      {p && (
        <p className="hidden text-xs text-muted-foreground lg:block">
          {count(p.going, "Run", "Runs")} going, {p.waiting} waiting
          <br />
          {p.machines.length > 0
            ? `${p.reached} of ${count(p.machines.length, "Machine", "Machines")} answered`
            : "No Machines yet"}
        </p>
      )}
      <LiveState pool={pool} />
    </div>
  )
}

export function Layout() {
  const path = useRouterState({ select: (s) => s.location.pathname })
  const here = pageAt(path)
  const { updated } = useSession()
  const pool = useLiveWhileVisible<Pool>("/api/pool")
  const [notice, setNotice] = useState<{ path: string; notice: Notice }>()
  const [past, setPast] = useState<Past[]>([])
  const [raised, setRaised] = useState<Record<string, Alert>>({})
  const dismiss = useCallback(() => setNotice(undefined), [])
  const say = (n?: Notice) => {
    setNotice(n && { path, notice: n })
    if (n) {
      setPast((all) => [{ ...n, at: Date.now() }, ...all].slice(0, 8))
    }
  }
  const raise = useCallback((id: string, alert?: Alert) => {
    setRaised(({ [id]: _, ...others }) => (alert ? { ...others, [id]: alert } : others))
  }, [])
  if (notice && notice.path !== path) {
    setNotice(undefined)
  }
  useEffect(() => {
    document.title = here ? `${here.title} · ibx` : "ibx"
  }, [here])
  return (
    <PoolContext value={pool}>
      <div className="min-h-dvh lg:grid lg:grid-cols-[13.5rem_minmax(0,1fr)]">
        <a
          href="#content"
          className="absolute -left-[100vw] z-50 rounded-md bg-foreground px-4 py-2 text-background focus:top-4 focus:left-4"
        >
          Skip to the content
        </a>
        <header className="flex items-center justify-between border-b px-4 py-3 lg:sticky lg:top-0 lg:h-dvh lg:flex-col lg:items-stretch lg:justify-start lg:gap-6 lg:border-r lg:border-b-0 lg:p-3 lg:pt-5">
          <div className="contents lg:flex lg:items-center lg:justify-between lg:pr-1">
            <p className="font-mono text-lg font-semibold tracking-tight lg:px-3">ibx</p>
            <Tray
              alerts={gathered([
                ...poolAlerts(pool),
                ...updateAlerts(updated),
                ...Object.values(raised),
              ])}
              past={past}
              className="max-lg:order-last max-lg:ml-3"
            />
          </div>
          <nav
            aria-label="Pages"
            className="fixed inset-x-0 bottom-0 z-30 border-t bg-background px-2 pt-1 pb-[max(0.25rem,env(safe-area-inset-bottom))] lg:static lg:border-0 lg:bg-transparent lg:p-0"
          >
            <ul className="grid grid-cols-5 gap-1 lg:grid-cols-1 lg:gap-0.5">
              {pages.map((page) => (
                <li
                  key={page.path}
                  className={cn(
                    "min-w-0",
                    page.setup && "hidden lg:block",
                    page.path === "/machines" && "lg:mt-4 lg:border-t lg:pt-4",
                  )}
                >
                  <NavItem page={page} here={page === here} pool={pool.data} />
                </li>
              ))}
              <li className="lg:hidden">
                <More here={here} />
              </li>
            </ul>
          </nav>
          <PoolState pool={pool} />
        </header>
        <main
          id="content"
          tabIndex={-1}
          className="mx-auto w-full max-w-[90rem] min-w-0 px-4 pt-5 pb-24 outline-none lg:px-8 lg:pt-6 lg:pb-12"
        >
          <StatusLine notice={notice?.notice} dismiss={dismiss} />
          <RaiseContext value={raise}>
            <NoticeContext value={say}>
              <div className={cn(pool.connection === "lost" && "opacity-60")}>
                <Outlet />
              </div>
            </NoticeContext>
          </RaiseContext>
        </main>
      </div>
    </PoolContext>
  )
}
