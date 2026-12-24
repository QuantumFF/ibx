import {
  CircleFadingArrowUp,
  FolderGit2,
  History,
  LayoutDashboard,
  ListOrdered,
  type LucideIcon,
  Server,
  ShieldCheck,
} from "lucide-react"

export type Page = {
  path: "/" | "/runs" | "/queue" | "/approvals" | "/machines" | "/projects" | "/updates"
  title: string
  icon: LucideIcon
  setup?: boolean
}

export const pages: Page[] = [
  { path: "/", title: "Pool", icon: LayoutDashboard },
  { path: "/runs", title: "Runs", icon: History },
  { path: "/queue", title: "Queue", icon: ListOrdered },
  { path: "/approvals", title: "Approvals", icon: ShieldCheck },
  { path: "/machines", title: "Machines", icon: Server, setup: true },
  { path: "/projects", title: "Projects", icon: FolderGit2, setup: true },
  { path: "/updates", title: "Updates", icon: CircleFadingArrowUp, setup: true },
]

export function pageAt(path: string) {
  return pages.find((p) => p.path === (path === "/run" ? "/runs" : path))
}
