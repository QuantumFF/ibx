import {
  CircleFadingArrowUp,
  FolderGit2,
  History,
  LayoutDashboard,
  ListOrdered,
  type LucideIcon,
  Server,
  ShieldCheck,
  SquareTerminal,
} from "lucide-react"

export type Group = "Now" | "History" | "Setup"

export type Page = {
  path: string
  title: string
  group: Group
  icon: LucideIcon
  lede: string
  hidden?: boolean
}

export const groups: Group[] = ["Now", "History", "Setup"]

export const pages: Page[] = [
  {
    path: "/",
    title: "Pool",
    group: "Now",
    icon: LayoutDashboard,
    lede: "What every Machine is doing, what waits, and how Runs went.",
  },
  {
    path: "/queue",
    title: "Queue",
    group: "Now",
    icon: ListOrdered,
    lede: "Runs waiting for a Machine with room, in the order each Machine takes them.",
  },
  {
    path: "/approvals",
    title: "Approvals",
    group: "Now",
    icon: ShieldCheck,
    lede: "sudo commands and Project settings that wait for a person. Runs that need them wait too.",
  },
  {
    path: "/runs",
    title: "Runs",
    group: "History",
    icon: History,
    lede: "Every Run in the log on this computer, newest first.",
  },
  {
    path: "/run",
    title: "Run",
    group: "History",
    icon: SquareTerminal,
    lede: "One Run's command, output and timing.",
    hidden: true,
  },
  {
    path: "/machines",
    title: "Machines",
    group: "Setup",
    icon: Server,
    lede: "Add, Pause and remove Machines, and change their settings.",
  },
  {
    path: "/projects",
    title: "Projects",
    group: "Setup",
    icon: FolderGit2,
    lede: "Each Project's Checkouts, permissions, Project Secrets and settings.",
  },
  {
    path: "/updates",
    title: "Updates",
    group: "Setup",
    icon: CircleFadingArrowUp,
    lede: "Which build of ibx this computer runs, and how it gets the next one.",
  },
]
