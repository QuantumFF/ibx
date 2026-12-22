import { Link } from "@tanstack/react-router"
import { Button } from "@ui-sdk/react/button"
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "@ui-sdk/react/collapsible"
import { ScrollArea, ScrollAreaContent, ScrollAreaViewport } from "@ui-sdk/react/scroll-area"
import { ChevronDown, ChevronRight, SearchX, Square } from "lucide-react"
import { type ReactNode, useState } from "react"
import { useAct } from "./act"
import { Trouble } from "./alerts"
import type { Chunk, LoggedRun, Output, Segment, Run as Shown, Stop } from "./api.gen"
import { Key, Legend, PastRuns, pastLegend, usual } from "./charts"
import { cn } from "./cn"
import { button, destructive, onward, textLink } from "./controls"
import { CopyButton } from "./copy"
import {
  ago,
  clock,
  date,
  dayOf,
  ended,
  known,
  sentence,
  shortPath,
  size,
  span,
  when,
} from "./format"
import { useLive } from "./live"
import { lookOf, marksOf, OutcomeIcon, result } from "./logged"
import { Elapsed } from "./machine-row"
import { useNow } from "./now"
import { card, Empty, Fact, Loading, Panel, Prose, Words } from "./ui"

export type RunSearch = { id: string }

export function runSearch(search: Record<string, unknown>): RunSearch {
  return { id: search.id === undefined ? "" : String(search.id) }
}

function state(o: Output) {
  if (!o.finished) {
    return "running"
  }
  if (o.exit === undefined) {
    return "finished"
  }
  return `finished with exit code ${o.exit}${o.ending ? ` (${o.ending})` : ""}`
}

type Stretch = { text: string; stderr: boolean; at: number }

function stretches(chunks: Chunk[]) {
  const all: Stretch[] = []
  let at = 0
  for (const { text, stderr } of chunks) {
    for (const piece of text.split(/(?<=\n)/)) {
      const last = all.at(-1)
      if (last && !last.text.endsWith("\n") && stderr && !last.stderr) {
        const line = last.text.lastIndexOf("\n") + 1
        const begun = last.text.slice(line)
        last.text = last.text.slice(0, line)
        if (last.text === "") {
          all.pop()
        }
        all.push({ text: begun + piece, stderr: true, at: at - begun.length })
      } else if (last && (last.stderr === stderr || !last.text.endsWith("\n"))) {
        last.text += piece
      } else {
        all.push({ text: piece, stderr, at })
      }
      at += piece.length
    }
  }
  return all
}

function OutputPane({ id, o }: { id: string; o: Output }) {
  const errors = o.chunks.some((c) => c.stderr)
  const mixed = errors && o.chunks.some((c) => !c.stderr)
  return (
    <section aria-labelledby="output-heading" className={cn(card, "overflow-hidden")}>
      <div className="flex min-h-12 flex-wrap items-center gap-x-4 gap-y-1 border-b px-4 py-1.5">
        <h2 id="output-heading" className="text-[0.9375rem] font-semibold">
          Output
        </h2>
        {errors && (
          <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
            {mixed && <span aria-hidden="true" className="h-3 w-0.5 bg-muted-foreground" />}
            {mixed ? "Standard error" : "All of it standard error"}
          </span>
        )}
        {o.chunks.length > 0 && (
          <span className="ml-auto">
            <CopyButton
              id="copy-output"
              name="the output"
              text={() => o.chunks.map((c) => c.text).join("")}
            />
          </span>
        )}
      </div>
      {o.skipped > 0 && (
        <p className="border-b px-4 py-2 text-xs text-muted-foreground">
          The first {size(o.skipped)} are left out.{" "}
          <code className="font-mono text-foreground">ibx output {id}</code> prints all of it.
        </p>
      )}
      {o.chunks.length === 0 ? (
        <p className="px-4 py-8 text-center text-muted-foreground">
          {o.finished ? "The command printed nothing." : "No output yet."}
        </p>
      ) : (
        <ScrollArea stickToEnd className="relative">
          <ScrollAreaViewport
            role="region"
            aria-label="Output of the Run"
            className="max-h-[calc(round(down,min(38rem,65dvh),1lh)+0.75rem)] overflow-auto bg-background px-4 py-3 font-mono text-[0.8125rem] leading-relaxed outline-none focus-visible:ring-[3px] focus-visible:ring-ring focus-visible:ring-inset"
          >
            <ScrollAreaContent>
              <pre
                id="output"
                className="font-mono text-[0.8125rem] leading-relaxed whitespace-pre-wrap [overflow-wrap:anywhere]"
              >
                {stretches(o.chunks).map(({ text, stderr, at }) => (
                  <span
                    key={at}
                    data-stderr={stderr}
                    className={cn(
                      "block",
                      stderr && mixed && "-ml-3 border-l-2 border-muted-foreground pl-[0.625rem]",
                    )}
                  >
                    {text.length > 1 && text.endsWith("\n") ? text.slice(0, -1) : text}
                  </span>
                ))}
              </pre>
            </ScrollAreaContent>
          </ScrollAreaViewport>
        </ScrollArea>
      )}
    </section>
  )
}

function StopButton({ id }: { id: string }) {
  const act = useAct()
  const request: Stop = { run: id }
  return (
    <Button
      id="stop"
      onClick={() => act("/api/run/stop", request)}
      className={cn(destructive, "max-sm:w-full")}
    >
      <Square aria-hidden="true" />
      Stop this Run
    </Button>
  )
}

function Command({ command, title }: { command: string; title: string }) {
  if (command.trim() === title) {
    return null
  }
  const lines = command.trimEnd().split("\n").length
  return (
    <Collapsible className={cn(card, "overflow-hidden")}>
      <div className="flex items-center gap-2 pr-3">
        <CollapsibleTrigger
          id="show-command"
          className="group flex min-w-0 flex-1 items-center gap-2 px-4 py-3 text-left outline-none focus-visible:ring-[3px] focus-visible:ring-ring focus-visible:ring-inset"
        >
          <ChevronDown
            aria-hidden="true"
            className="size-4 shrink-0 -rotate-90 text-muted-foreground transition-transform group-aria-expanded:rotate-0 motion-reduce:transition-none"
          />
          <span className="font-semibold">Full command</span>
          <span className="truncate text-xs text-muted-foreground">
            {lines > 1 ? `${lines} lines` : `${command.length} characters`}
          </span>
        </CollapsibleTrigger>
        <CopyButton id="copy-command" name="the command" text={() => command} />
      </div>
      <CollapsiblePanel className="border-t bg-background">
        <pre
          id="full-command"
          className="max-h-96 overflow-auto px-4 py-3 font-mono text-[0.8125rem] leading-relaxed whitespace-pre-wrap [overflow-wrap:anywhere]"
        >
          {command}
        </pre>
      </CollapsiblePanel>
    </Collapsible>
  )
}

function Waterfall({ segments }: { segments: Segment[] }) {
  return (
    <dl className="grid gap-3">
      {segments.map((s) => (
        <div key={s.tone} className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-3 gap-y-1">
          <dt>{s.name}</dt>
          <dd className="text-right tabular-nums">{span(s.took_ms)}</dd>
          <dd aria-hidden="true" className="relative col-span-2 h-1.5 rounded-[1px] bg-secondary">
            <span
              className={cn(
                "absolute inset-y-0 max-w-full min-w-1 rounded-[1px]",
                s.tone === "command" ? "bg-data" : "bg-level",
              )}
              style={{
                left: `${Math.min(s.at, 98.5)}%`,
                width: `${s.width}%`,
              }}
            />
          </dd>
        </div>
      ))}
    </dl>
  )
}

type Head = {
  look: string
  said: string
  title: string
  machine: string
  started?: string
  took?: number
}

function headOf(shown: Shown): Head | undefined {
  const { output: o, logged: l } = shown
  if (l) {
    const said = o?.finished && o.ending ? `${result(l)} (${o.ending})` : result(l)
    return {
      look: lookOf(l),
      said,
      title: l.title,
      machine: l.machine,
      started: l.start,
      took: l.took_ms,
    }
  }
  if (!o) {
    return undefined
  }
  const failed = o.exit !== undefined && o.exit !== 0
  return {
    look: o.finished ? (failed ? "failed" : "ok") : "going",
    said: !o.finished ? "Running" : o.exit === undefined ? "Finished" : `Exit code ${o.exit}`,
    title: o.title,
    machine: o.machine,
    started: o.started,
  }
}

const said: Record<string, string> = {
  failed: "text-destructive",
  broke: "text-warn",
  going: "text-brand",
}

function Facts({ head, shown }: { head: Head; shown: Shown }) {
  const now = useNow()
  const [open, setOpen] = useState(false)
  const { output: o, logged: l } = shown
  const checkout = l?.checkout || o?.checkout
  const from = l?.sender || o?.from
  const more = open ? "" : "max-sm:hidden"
  const today = head.started !== undefined && dayOf(head.started, now) === "Today"
  return (
    <div className="relative border-t">
      <dl
        id="facts"
        className="grid grid-cols-3 gap-x-4 gap-y-4 p-4 max-sm:pb-3 lg:gap-x-6 lg:p-5 xl:auto-cols-fr xl:grid-flow-col xl:grid-cols-none"
      >
        {head.machine && (
          <Fact term="Machine">
            <Link
              to="/machines"
              search={{ machine: head.machine }}
              className="rounded-sm outline-none hover:underline focus-visible:ring-[3px] focus-visible:ring-ring"
            >
              {head.machine}
            </Link>
          </Fact>
        )}
        <Fact term={head.took === undefined ? "Running for" : "Took"}>
          <span className="tabular-nums">
            {head.took !== undefined ? (
              span(head.took)
            ) : known(head.started) ? (
              <Elapsed since={head.started ?? ""} />
            ) : (
              "–"
            )}
          </span>
        </Fact>
        {head.started && known(head.started) && (
          <Fact term="Started">
            {head.took === undefined ? (
              clock(head.started)
            ) : (
              <time dateTime={head.started} title={when(head.started)}>
                {today ? clock(head.started) : `${date(head.started)}, ${clock(head.started)}`}
                {today && <span className="max-sm:hidden">, {ago(head.started, now)}</span>}
              </time>
            )}
          </Fact>
        )}
        {checkout && (
          <Fact term="Checkout" className={cn("col-span-3 sm:col-span-2", more)}>
            <Link
              to="/runs"
              search={{ checkout }}
              title={checkout}
              className="block truncate rounded-sm outline-none hover:underline focus-visible:ring-[3px] focus-visible:ring-ring"
            >
              {shortPath(checkout)}
            </Link>
          </Fact>
        )}
        {(l?.agent || from) && (
          <Fact term="Sent by" className={cn("max-sm:col-span-2", more)}>
            {[l?.agent, from].filter(Boolean).join(" on ")}
          </Fact>
        )}
        {l && l.peak_memory > 0 && (
          <Fact term="Peak memory" className={more}>
            {size(l.peak_memory)}
          </Fact>
        )}
      </dl>
      {(checkout || from) && (
        <Button
          id="more-facts"
          aria-expanded={open}
          aria-controls="facts"
          onClick={() => setOpen(!open)}
          className="flex min-h-11 w-full items-center justify-center gap-1.5 border-t text-xs text-muted-foreground outline-none focus-visible:ring-[3px] focus-visible:ring-ring focus-visible:ring-inset sm:hidden"
        >
          {open ? "Fewer details" : l ? "Checkout, Sender and memory" : "Checkout and Sender"}
          <ChevronDown aria-hidden="true" className={cn("size-3.5", open && "rotate-180")} />
        </Button>
      )}
    </div>
  )
}

function Header({ shown, head }: { shown: Shown; head: Head }) {
  const { output: o, logged: l } = shown
  return (
    <section
      id="run"
      aria-labelledby="run-heading"
      data-logged={l?.run}
      className={cn(card, "overflow-hidden")}
    >
      <div className="flex flex-wrap items-start gap-4 p-4 lg:p-5">
        <OutcomeIcon look={head.look} large />
        <div className="grid min-w-0 flex-1 basis-60 gap-1">
          <h1
            id="run-heading"
            data-command
            title={head.title}
            className="line-clamp-3 font-mono text-base leading-snug font-semibold [overflow-wrap:anywhere] lg:text-lg"
          >
            <Words text={head.title} />
          </h1>
          <div className="flex flex-wrap items-center gap-2">
            <span className={said[head.look] ?? "text-muted-foreground"}>
              {[head.said, ...(l ? marksOf(l) : [])].join(", ")}
            </span>
            {o && (
              <span data-state className="sr-only">
                On {o.machine}, {state(o)}
              </span>
            )}
          </div>
        </div>
        {o && !o.finished && <StopButton id={shown.id} />}
      </div>
      {l?.error && (
        <p className="border-t px-4 py-3 [overflow-wrap:anywhere] lg:px-5">
          <strong className="font-semibold">ibx couldn't finish this Run.</strong>{" "}
          <Prose text={ended(l.error)} />
        </p>
      )}
      <Facts head={head} shown={shown} />
    </section>
  )
}

function Side({ shown, wide }: { shown: Shown; wide: boolean }) {
  const l: LoggedRun | undefined = shown.logged
  const reason = l?.reason || shown.output?.reason
  const past = shown.history
  const panels: ReactNode[] = []
  if (l && l.segments.length > 0) {
    panels.push(
      <Panel key="phases" id="phases" title="Where the time went">
        <Waterfall segments={l.segments} />
      </Panel>,
    )
  }
  if (past.length > 1) {
    panels.push(
      <Panel
        key="history"
        id="history"
        title={`Last ${past.length} Runs of this command`}
        aside={
          <Link
            id="same-command"
            to="/runs"
            search={{ command: l?.command ?? shown.output?.command }}
            className={onward}
          >
            All
            <span className="sr-only"> Runs of this command</span>
            <ChevronRight aria-hidden="true" />
          </Link>
        }
      >
        <PastRuns past={past} shown={shown.id} />
        <div className="mt-3 grid gap-1.5">
          <Legend items={pastLegend(past)} />
          <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
            <Key mark="dashes" colour="var(--foreground)" />
            Median {span(usual(past))}
          </p>
        </div>
      </Panel>,
    )
  }
  if (reason) {
    panels.push(
      <Panel key="reason" id="reason" title="Why this Machine">
        <p data-reason className="[overflow-wrap:anywhere] text-muted-foreground">
          <span className="sr-only">Why there: </span>
          <Prose text={ended(reason)} />
        </p>
      </Panel>,
    )
  }
  if (panels.length === 0) {
    return null
  }
  return (
    <div className={cn("grid gap-4", wide ? "md:grid-cols-2 xl:grid-cols-3" : "items-start")}>
      {panels}
    </div>
  )
}

export function Run({ search }: { search: RunSearch }) {
  const live = useLive<Shown>(`/api/run?${new URLSearchParams({ id: search.id })}`)
  const shown = live.data?.id === search.id ? live.data : undefined
  const head = shown && headOf(shown)
  const o = shown?.output
  const command = shown?.logged?.command ?? o?.command
  return (
    <div className="grid gap-4">
      <nav aria-label="Breadcrumb" className="flex min-h-9 items-center gap-1.5">
        <Link to="/runs" className={textLink}>
          Runs
        </Link>
        <ChevronRight aria-hidden="true" className="size-4 text-muted-foreground" />
        <span className="truncate font-mono text-xs">{search.id}</span>
      </nav>
      <Trouble what="the Run" live={live} />
      {!shown && !live.problem && <Loading what="the Run" />}
      {shown && !head && (
        <section className={card}>
          <h1 className="sr-only">Run {shown.id}</h1>
          <Empty icon={SearchX} title="ibx can't find this Run">
            <p data-output-error>{sentence(shown.unread.replace(` ${shown.id}`, ""))}</p>
            <Link to="/runs" className={cn(button, "mt-3")}>
              All Runs
            </Link>
          </Empty>
        </section>
      )}
      {shown && head && (
        <>
          <Header shown={shown} head={head} />
          <div className={cn("grid items-start gap-4", o && "xl:grid-cols-[minmax(0,1fr)_22rem]")}>
            <div className="grid min-w-0 gap-4">
              {command && <Command command={command} title={head.title} />}
              {o && <OutputPane id={shown.id} o={o} />}
              {!o && shown.unread && (
                <section className={cn(card, "p-4 lg:p-5")} aria-label="Output">
                  <p data-output-error className="text-muted-foreground">
                    No Machine keeps this Run's output any more.
                  </p>
                </section>
              )}
            </div>
            <Side shown={shown} wide={!o} />
          </div>
        </>
      )}
    </div>
  )
}
