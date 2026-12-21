import { createRootRoute, createRoute, createRouter, RouterProvider } from "@tanstack/react-router"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { Layout } from "./layout"
import { Projects } from "./projects"
import { Queue } from "./queue"
import "./index.css"

const root = createRootRoute({ component: Layout })

const queue = createRoute({ getParentRoute: () => root, path: "/queue", component: Queue })

const projects = createRoute({
  getParentRoute: () => root,
  path: "/projects",
  component: Projects,
})

const router = createRouter({ routeTree: root.addChildren([queue, projects]) })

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
