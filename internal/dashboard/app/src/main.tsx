import {
  createRootRoute,
  createRoute,
  createRouter,
  parseSearchWith,
  RouterProvider,
  stringifySearchWith,
} from "@tanstack/react-router"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { Layout } from "./layout"
import { Queue } from "./queue"
import { Run, runSearch } from "./run"
import { Runs, runsSearch } from "./runs"
import "./index.css"

const root = createRootRoute({ component: Layout })

const queue = createRoute({ getParentRoute: () => root, path: "/queue", component: Queue })

const runs = createRoute({
  getParentRoute: () => root,
  path: "/runs",
  validateSearch: runsSearch,
  component: function RunsPage() {
    return <Runs search={runs.useSearch()} />
  },
})

const run = createRoute({
  getParentRoute: () => root,
  path: "/run",
  validateSearch: runSearch,
  component: function RunPage() {
    return <Run search={run.useSearch()} />
  },
})

const router = createRouter({
  routeTree: root.addChildren([queue, runs, run]),
  parseSearch: parseSearchWith((value) => value),
  stringifySearch: stringifySearchWith(String),
})

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router
  }
}

const container = document.getElementById("root")
if (container) {
  createRoot(container).render(
    <StrictMode>
      <RouterProvider router={router} />
    </StrictMode>,
  )
}
