import { createRootRoute, createRoute, createRouter, RouterProvider } from "@tanstack/react-router"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { Approvals } from "./approvals"
import { Layout } from "./layout"
import { Queue } from "./queue"
import "./index.css"

const root = createRootRoute({ component: Layout })

const queue = createRoute({ getParentRoute: () => root, path: "/queue", component: Queue })

const approvals = createRoute({
  getParentRoute: () => root,
  path: "/approvals",
  component: Approvals,
})

const router = createRouter({ routeTree: root.addChildren([queue, approvals]) })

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
