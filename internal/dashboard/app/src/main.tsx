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
import { Approvals } from "./approvals"
import { Layout } from "./layout"
import { Machines, machinesSearch } from "./machines"
import { Pool, validatePoolSearch } from "./pool"
import { Projects, projectsSearch } from "./projects"
import { Queue } from "./queue"
import { Run, runSearch } from "./run"
import { Runs, runsSearch } from "./runs"
import { Updates } from "./updates"
import "./index.css"

const root = createRootRoute({ component: Layout })

const pool = createRoute({
  getParentRoute: () => root,
  path: "/",
  component: Pool,
  validateSearch: validatePoolSearch,
})

const queue = createRoute({ getParentRoute: () => root, path: "/queue", component: Queue })

const machines = createRoute({
  getParentRoute: () => root,
  path: "/machines",
  validateSearch: machinesSearch,
  component: function MachinesPage() {
    return <Machines search={machines.useSearch()} />
  },
})

const approvals = createRoute({
  getParentRoute: () => root,
  path: "/approvals",
  component: Approvals,
})

const projects = createRoute({
  getParentRoute: () => root,
  path: "/projects",
  validateSearch: projectsSearch,
  component: function ProjectsPage() {
    return <Projects search={projects.useSearch()} />
  },
})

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

const updates = createRoute({ getParentRoute: () => root, path: "/updates", component: Updates })

const router = createRouter({
  routeTree: root.addChildren([pool, queue, machines, approvals, runs, run, projects, updates]),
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
