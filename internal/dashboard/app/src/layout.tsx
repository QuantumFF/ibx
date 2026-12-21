import { Link, Outlet, useRouterState } from "@tanstack/react-router"
import { useEffect, useState } from "react"
import { type Notice, NoticeContext, StatusLine } from "./notice"
import { groups, type Page, pages } from "./pages"

const item =
  "flex items-center gap-3 rounded-xl px-3 py-2 text-[0.9375rem] text-muted-foreground hover:bg-accent hover:text-foreground aria-[current=page]:bg-accent aria-[current=page]:font-medium aria-[current=page]:text-foreground [&>svg]:size-[1.125rem] [&>svg]:shrink-0"

function NavItem({ page }: { page: Page }) {
  const Icon = page.icon
  const inner = (
    <>
      <Icon aria-hidden="true" />
      <span>{page.title}</span>
    </>
  )
  if (page.inApp) {
    return (
      <Link to={page.path} className={item}>
        {inner}
      </Link>
    )
  }
  return (
    <a href={page.path} className={item}>
      {inner}
    </a>
  )
}

export function Layout() {
  const path = useRouterState({ select: (s) => s.location.pathname })
  const page = pages.find((p) => p.path === path)
  const [notice, setNotice] = useState<{ path: string; notice: Notice }>()
  useEffect(() => {
    document.title = page ? `${page.title} · ibx` : "ibx"
  }, [page])
  return (
    <div className="grid min-h-screen grid-cols-1 grid-rows-[auto_1fr] gap-2 p-2 lg:grid-rows-1 lg:grid-cols-[15rem_minmax(0,1fr)] lg:gap-3 lg:p-3">
      <a
        href="#content"
        className="absolute -left-[100vw] z-10 rounded-md bg-foreground px-4 py-2 text-background focus:top-4 focus:left-4"
      >
        Skip to the content
      </a>
      <header className="px-1 pt-2 lg:sticky lg:top-3 lg:self-start lg:px-2 lg:py-3">
        <p className="mb-3 px-2 text-xl font-semibold tracking-tight lg:mb-7">ibx</p>
        <nav aria-label="Pages" className="flex flex-wrap gap-1 lg:block">
          {groups.map((group) => (
            <div key={group} className="contents lg:block">
              <p
                id={`nav-${group}`}
                className="sr-only lg:not-sr-only lg:mx-3 lg:mt-6 lg:mb-2 lg:block lg:font-mono lg:text-[0.6875rem] lg:font-medium lg:tracking-[0.16em] lg:text-muted-foreground lg:uppercase"
              >
                {group}
              </p>
              <ul
                aria-labelledby={`nav-${group}`}
                className="flex flex-wrap gap-1 lg:grid lg:gap-0.5"
              >
                {pages
                  .filter((p) => p.group === group && !p.hidden)
                  .map((p) => (
                    <li key={p.path}>
                      <NavItem page={p} />
                    </li>
                  ))}
              </ul>
            </div>
          ))}
        </nav>
      </header>
      <main
        id="content"
        tabIndex={-1}
        className="min-w-0 rounded-[1.25rem] border bg-panel p-4 outline-none lg:rounded-[1.75rem] lg:p-7"
      >
        <div className="mb-6">
          <h1 className="text-[1.625rem] font-semibold tracking-tight lg:text-[2rem]">
            {page?.title}
          </h1>
          <p className="mt-1.5 text-[1.0625rem] text-muted-foreground">{page?.lede}</p>
        </div>
        <StatusLine notice={notice?.path === path ? notice.notice : undefined} />
        <NoticeContext value={(n) => setNotice({ path, notice: n })}>
          <Outlet />
        </NoticeContext>
      </main>
    </div>
  )
}
