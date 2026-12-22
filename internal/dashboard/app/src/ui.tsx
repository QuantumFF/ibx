import { type LucideIcon, TriangleAlert } from "lucide-react"
import { Fragment, type ReactNode } from "react"
import { cn } from "./cn"
import { ago, homePath, when } from "./format"
import { named } from "./known-settings"
import { useMachineColour } from "./pool-context"

export const card = "min-w-0 rounded-xl border bg-card text-card-foreground"

export function PageHead({
  title,
  inside = false,
  children,
}: {
  title: ReactNode
  inside?: boolean
  children?: ReactNode
}) {
  return (
    <div
      className={cn(
        "mb-5 flex min-h-9 flex-wrap items-center justify-between gap-x-4 gap-y-3",
        inside && "max-lg:mb-0 max-lg:min-h-0",
      )}
    >
      <h1 className={cn("text-2xl font-semibold tracking-tight", inside && "max-lg:sr-only")}>
        {title}
      </h1>
      {children}
    </div>
  )
}

export function Panel({
  id,
  title,
  aside,
  className,
  children,
}: {
  id: string
  title: ReactNode
  aside?: ReactNode
  className?: string
  children: ReactNode
}) {
  return (
    <section
      id={id}
      aria-labelledby={`${id}-heading`}
      className={cn(card, "p-4 lg:p-5", className)}
    >
      <div className="mb-4 flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
        <h2 id={`${id}-heading`} className="text-[0.9375rem] font-semibold">
          {title}
        </h2>
        {aside}
      </div>
      {children}
    </section>
  )
}

const tones: Record<string, { badge: string; dot: string }> = {
  ok: { badge: "border-ok/40 bg-ok/10 text-ok", dot: "bg-ok" },
  bad: {
    badge: "border-destructive/45 bg-destructive/10 text-destructive",
    dot: "bg-destructive",
  },
  busy: { badge: "border-busy/45 bg-busy/10 text-busy", dot: "bg-busy" },
  warn: { badge: "border-warn/45 bg-warn/10 text-warn", dot: "bg-warn" },
  idle: { badge: "text-muted-foreground", dot: "bg-muted-foreground" },
}

export const toneText: Record<string, string> = {
  ok: "text-ok",
  bad: "text-destructive",
  busy: "text-busy",
  warn: "text-warn",
  idle: "text-muted-foreground",
}

export function Badge({
  tone = "idle",
  dot = false,
  children,
}: {
  tone?: string
  dot?: boolean
  children: ReactNode
}) {
  const colours = tones[tone] ?? tones.idle
  return (
    <span
      className={cn(
        "inline-flex w-fit shrink-0 items-center gap-1.5 rounded-full border px-2 py-0.5 text-xs font-medium whitespace-nowrap [&>svg]:size-3",
        colours?.badge,
      )}
    >
      {dot && <span aria-hidden="true" className={cn("size-1.5 rounded-full", colours?.dot)} />}
      {children}
    </span>
  )
}

export function MachineName({ name, className }: { name: string; className?: string }) {
  const colour = useMachineColour()
  return (
    <span className={cn("inline-flex min-w-0 items-center gap-1.5", className)}>
      <span
        aria-hidden="true"
        className="size-2 shrink-0 rounded-[3px]"
        style={{ background: colour(name) }}
      />
      <span className="truncate">{name}</span>
    </span>
  )
}

export function Moment({ time, now }: { time: string; now: number }) {
  return (
    <time dateTime={time} title={when(time)} className="whitespace-nowrap">
      {ago(time, now)}
    </time>
  )
}

export function Empty({
  icon: Icon,
  title,
  children,
}: {
  icon?: LucideIcon
  title: ReactNode
  children?: ReactNode
}) {
  return (
    <div className="grid justify-items-center gap-2 px-4 py-10 text-center">
      {Icon && (
        <span className="grid size-10 place-items-center rounded-full border bg-secondary/40 text-muted-foreground">
          <Icon aria-hidden="true" className="size-5" />
        </span>
      )}
      <p className="font-medium">{title}</p>
      {children && <div className="max-w-md text-muted-foreground">{children}</div>}
    </div>
  )
}

export function Callout({
  tone,
  icon: Icon = TriangleAlert,
  alert = false,
  action,
  children,
}: {
  tone: "warn" | "bad"
  icon?: LucideIcon
  alert?: boolean
  action?: ReactNode
  children: ReactNode
}) {
  return (
    <div
      role={alert ? "alert" : undefined}
      className={cn(
        "flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg border px-3 py-2 [overflow-wrap:anywhere]",
        tone === "warn"
          ? "border-warn/40 bg-warn/8 [&>svg]:text-warn"
          : "border-destructive/45 bg-destructive/10 [&>svg]:text-destructive",
      )}
    >
      <Icon aria-hidden="true" className="size-4 shrink-0" />
      <div className="min-w-0 flex-1">{children}</div>
      {action}
    </div>
  )
}

export function Loading({
  rows = 3,
  tiles = 0,
  what,
}: {
  rows?: number
  tiles?: number
  what: string
}) {
  const block = "block animate-pulse rounded-xl border bg-secondary/70 motion-reduce:animate-none"
  return (
    <div role="status" className="grid gap-3">
      <span className="sr-only">Loading {what}</span>
      {tiles > 0 && (
        <span aria-hidden="true" className="grid grid-cols-6 gap-2 md:grid-cols-5 md:gap-3">
          {Array.from({ length: tiles }, (_, i) => `tile-${i}`).map((tile) => (
            <span
              key={tile}
              className={cn(block, "h-26 max-md:col-span-2 max-md:nth-[n+4]:col-span-3")}
            />
          ))}
        </span>
      )}
      {Array.from({ length: rows }, (_, i) => `row-${i}`).map((row) => (
        <span key={row} aria-hidden="true" className={cn(block, "h-20")} />
      ))}
    </div>
  )
}

export function Path({ path }: { path: string }) {
  return <Breakable text={homePath(path)} />
}

export function Prose({ text }: { text: string }) {
  const parts = named(text).split("`")
  if (parts.length % 2 === 0) {
    return named(text)
  }
  return parts
    .map((part, i) => ({ part, code: i % 2 === 1, at: parts.slice(0, i + 1).join("`") }))
    .map(({ part, code, at }) =>
      code ? (
        <code key={at} className="font-mono text-[0.95em]">
          {part}
        </code>
      ) : (
        part
      ),
    )
}

export function Words({ text }: { text: string }) {
  return text
    .split(" ")
    .map((word, i, words) => ({ word, at: words.slice(0, i + 1).join(" ") }))
    .map(({ word, at }, i) => (
      <Fragment key={at}>
        {i > 0 && " "}
        <span className="inline-block max-w-full">{word}</span>
      </Fragment>
    ))
}

export function Breakable({ text }: { text: string }) {
  return text
    .split("/")
    .map((part, i, parts) => ({ part, at: parts.slice(0, i + 1).join("/") }))
    .map(({ part, at }, i) => (
      <Fragment key={at}>
        {i > 0 && (
          <>
            /<wbr />
          </>
        )}
        {part}
      </Fragment>
    ))
}

export function Fact({
  term,
  className,
  children,
}: {
  term: string
  className?: string
  children: ReactNode
}) {
  return (
    <div className={cn("grid min-w-0 content-start gap-1", className)}>
      <dt className="text-xs text-muted-foreground">{term}</dt>
      <dd className="min-w-0 [overflow-wrap:anywhere]">{children}</dd>
    </div>
  )
}
