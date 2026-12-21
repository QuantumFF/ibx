import { createRootRoute, createRoute, createRouter, RouterProvider } from "@tanstack/react-router"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { Layout } from "./layout"
import { Machines } from "./machines"
import { Queue } from "./queue"
import "./index.css"

const root = createRootRoute({ component: Layout })

const queue = createRoute({ getParentRoute: () => root, path: "/queue", component: Queue })

const machines = createRoute({ getParentRoute: () => root, path: "/machines", component: Machines })

const router = createRouter({ routeTree: root.addChildren([queue, machines]) })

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
