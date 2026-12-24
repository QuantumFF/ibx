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
import { Devices } from "./devices"
import { Layout } from "./layout"
import { Machines, machinesSearch } from "./machines"
import { Pair, Paired } from "./pair"
import { Pool, validatePoolSearch } from "./pool"
import { Projects, projectsSearch } from "./projects"
import { Queue } from "./queue"
import { Run, runSearch } from "./run"
import { Runs, runsSearch } from "./runs"
import { Updates } from "./updates"
import "./index.css"

const root = createRootRoute()

const pair = createRoute({ getParentRoute: () => root, path: "/pair", component: Pair })

const paired = createRoute({
  getParentRoute: () => root,
  id: "paired",
  component: function PairedPages() {
    return (
      <Paired>
        <Layout />
      </Paired>
    )
  },
})

const pool = createRoute({
  getParentRoute: () => paired,
  path: "/",
  component: Pool,
  validateSearch: validatePoolSearch,
})

const queue = createRoute({ getParentRoute: () => paired, path: "/queue", component: Queue })

const machines = createRoute({
  getParentRoute: () => paired,
  path: "/machines",
  validateSearch: machinesSearch,
  component: function MachinesPage() {
    return <Machines search={machines.useSearch()} />
  },
})

const approvals = createRoute({
  getParentRoute: () => paired,
  path: "/approvals",
  component: Approvals,
})

const projects = createRoute({
  getParentRoute: () => paired,
  path: "/projects",
  validateSearch: projectsSearch,
  component: function ProjectsPage() {
    return <Projects search={projects.useSearch()} />
  },
})

const runs = createRoute({
  getParentRoute: () => paired,
  path: "/runs",
  validateSearch: runsSearch,
  component: function RunsPage() {
    return <Runs search={runs.useSearch()} />
  },
})

const run = createRoute({
  getParentRoute: () => paired,
  path: "/run",
  validateSearch: runSearch,
  component: function RunPage() {
    return <Run search={run.useSearch()} />
  },
})

const devices = createRoute({ getParentRoute: () => paired, path: "/devices", component: Devices })

const updates = createRoute({ getParentRoute: () => paired, path: "/updates", component: Updates })

const router = createRouter({
  routeTree: root.addChildren([
    pair,
    paired.addChildren([pool, queue, machines, approvals, runs, run, projects, devices, updates]),
  ]),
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
