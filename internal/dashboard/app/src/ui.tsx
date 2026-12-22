import type { LucideIcon } from "lucide-react"
import { type ComponentProps, Fragment, type ReactNode } from "react"
import { cn } from "./cn"
import { ago, homePath, sentence, when } from "./format"
import { named } from "./known-settings"

export const card = "min-w-0 rounded-xl border bg-card text-card-foreground"

export const strip = "grid gap-px overflow-hidden rounded-xl border bg-border"

export const fiveTiles =
  "grid-cols-6 md:grid-cols-5 [&>*]:max-md:col-span-2 [&>*:nth-child(n+4)]:max-md:col-span-3"

const ghost = "block h-3 rounded-sm bg-secondary"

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

export const headName = "text-lg leading-tight font-semibold [overflow-wrap:anywhere]"

export const bar = "px-4 py-3 lg:px-5"

export const code =
  "bg-background px-4 py-3 font-mono text-[0.8125rem] leading-relaxed whitespace-pre-wrap [overflow-wrap:anywhere] lg:px-5"

export function Head({
  name,
  state,
  under,
  action,
  className,
  children,
  ...props
}: ComponentProps<"section"> & {
  name: ReactNode
  state?: ReactNode
  under?: ReactNode
  action?: ReactNode
}) {
  return (
    <section {...props} className={cn(card, "grid gap-5 p-4 lg:p-5", className)}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="grid min-w-0 flex-1 basis-44 gap-1.5">
          <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
            {name}
            {state}
          </div>
          {under}
        </div>
        {action}
      </div>
      {children}
    </section>
  )
}

export function Panel({
  id,
  title,
  state,
  aside,
  className,
  children,
}: {
  id: string
  title: ReactNode
  state?: ReactNode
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
        <div className="flex min-w-0 items-baseline gap-3">
          <h2 id={`${id}-heading`} className="text-[0.9375rem] font-semibold">
            {title}
          </h2>
          {state}
        </div>
        {aside}
      </div>
      {children}
    </section>
  )
}

const tones: Record<string, { badge: string; dot: string }> = {
  ok: { badge: "text-muted-foreground", dot: "bg-ok" },
  bad: { badge: "text-destructive", dot: "bg-destructive" },
  busy: { badge: "text-muted-foreground", dot: "bg-brand" },
  warn: { badge: "text-warn", dot: "bg-warn" },
  idle: { badge: "text-muted-foreground", dot: "border border-muted-foreground" },
}

export function Badge({ tone = "idle", children }: { tone?: string; children: ReactNode }) {
  const colours = tones[tone] ?? tones.idle
  return (
    <span
      className={cn(
        "inline-flex w-fit shrink-0 items-center gap-1.5 text-xs whitespace-nowrap",
        colours?.badge,
      )}
    >
      <span aria-hidden="true" className={cn("size-1.5 rounded-full", colours?.dot)} />
      {children}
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
        <span className="grid size-10 place-items-center rounded-full border text-muted-foreground">
          <Icon aria-hidden="true" className="size-5" />
        </span>
      )}
      <p className="font-medium">{title}</p>
      {children && <div className="max-w-md text-muted-foreground">{children}</div>}
    </div>
  )
}

export function Reason({ text }: { text: string }) {
  const [said, ...raw] = text.split(/: (?=ssh: )/)
  return (
    <>
      <Prose text={sentence(said ?? text)} />
      {raw.length > 0 && (
        <span className="mt-0.5 block text-xs text-muted-foreground">{raw.join(": ")}</span>
      )}
    </>
  )
}

export function Aside({ children }: { children: ReactNode }) {
  return <p className="text-muted-foreground [overflow-wrap:anywhere]">{children}</p>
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
  return (
    <div role="status" className="grid animate-pulse gap-4 motion-reduce:animate-none">
      <span className="sr-only">Loading {what}</span>
      {tiles > 0 && (
        <span aria-hidden="true" className={cn(strip, fiveTiles)}>
          {Array.from({ length: tiles }, (_, i) => `tile-${i}`).map((tile) => (
            <span key={tile} className="grid h-24 content-center gap-3 bg-card px-3 lg:px-5">
              <span className={cn(ghost, "w-1/2")} />
              <span className={cn(ghost, "h-5 w-3/4")} />
            </span>
          ))}
        </span>
      )}
      <span aria-hidden="true" className={cn(card, "block divide-y")}>
        {Array.from({ length: rows }, (_, i) => `row-${i}`).map((row) => (
          <span key={row} className="grid h-20 content-center gap-3 px-4 lg:px-5">
            <span className={cn(ghost, "w-1/4")} />
            <span className={cn(ghost, "w-3/5")} />
          </span>
        ))}
      </span>
    </div>
  )
}

export function Place({ path }: { path: string }) {
  const short = homePath(path)
  const cut = short.lastIndexOf("/")
  return (
    <>
      <span className="block truncate font-medium">{short.slice(cut + 1)}</span>
      <span className="block truncate text-xs font-normal text-muted-foreground">
        {short.slice(0, cut) || "/"}
      </span>
    </>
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
