import { Button } from "@ui-sdk/react/button"
import { ScrollArea, ScrollAreaContent, ScrollAreaViewport } from "@ui-sdk/react/scroll-area"
import { Square } from "lucide-react"
import { useAct } from "./act"
import type { Chunk, Output, Run as Shown, Stop } from "./api.gen"
import { LiveState, useLive } from "./live"
import { Chips, OutcomeDot, PhaseNumbers, Summary, Timing } from "./logged"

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

function Badge({ o }: { o: Output }) {
  if (!o.finished) {
    return (
      <span className="rounded-full border border-busy/40 px-2.5 py-0.5 text-sm text-busy">
        running
      </span>
    )
  }
  if (o.exit === undefined) {
    return null
  }
  const tone = o.exit === 0 ? "border-ok/40 text-ok" : "border-destructive/45 text-destructive"
  return (
    <span className={`rounded-full border px-2.5 py-0.5 text-sm ${tone}`}>exit code {o.exit}</span>
  )
}

function placed(chunks: Chunk[]) {
  let at = 0
  return chunks.map((chunk) => {
    const p = { chunk, at }
    at += chunk.text.length
    return p
  })
}

function Following({ o }: { o: Output }) {
  if (o.chunks.length === 0) {
    return <p className="text-muted-foreground">No output yet.</p>
  }
  return (
    <>
      <p className="text-sm text-muted-foreground">Standard error is in italics.</p>
      <ScrollArea stickToEnd className="relative">
        <ScrollAreaViewport
          role="region"
          aria-label="Output of the Run"
          className="max-h-[32rem] overflow-auto rounded-lg border bg-background p-4 outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
        >
          <ScrollAreaContent>
            <pre
              id="output"
              className="font-mono text-sm whitespace-pre-wrap [overflow-wrap:anywhere]"
            >
              {placed(o.chunks).map(({ chunk, at }) =>
                chunk.stderr ? (
                  <span key={at} className="text-warn italic">
                    {chunk.text}
                  </span>
                ) : (
                  chunk.text
                ),
              )}
            </pre>
          </ScrollAreaContent>
        </ScrollAreaViewport>
      </ScrollArea>
    </>
  )
}

function StopButton({ id }: { id: string }) {
  const act = useAct()
  const request: Stop = { run: id }
  return (
    <Button
      id="stop"
      onClick={() => act("/api/run/stop", request)}
      className="inline-flex h-9 w-fit items-center gap-2 rounded-md border border-destructive/45 bg-destructive/10 px-4 text-sm font-medium outline-none hover:bg-destructive/20 focus-visible:ring-[3px] focus-visible:ring-ring/50"
    >
      <Square aria-hidden="true" className="size-4" />
      Stop this Run
    </Button>
  )
}

export function Run({ search }: { search: RunSearch }) {
  const live = useLive<Shown>(`/api/run?${new URLSearchParams({ id: search.id })}`)
  const shown = live.data
  const o = shown?.output
  const logged = shown?.logged
  return (
    <div className="grid gap-5">
      <LiveState connection={live.connection} />
      {live.problem && <p role="alert">ibx couldn't read the Run: {live.problem}</p>}
      {shown && (
        <section
          id="run"
          aria-labelledby="run-heading"
          className="grid gap-4 rounded-xl border bg-card p-4 [overflow-wrap:anywhere] lg:p-6"
        >
          <div className="flex flex-wrap items-center gap-3">
            <h2 id="run-heading" className="text-lg font-semibold">
              Run {shown.id}
            </h2>
            {o && <Badge o={o} />}
          </div>
          {shown.unread && (
            <p data-output-error>ibx can't show this Run's output: {shown.unread}</p>
          )}
          {o && (
            <>
              <p className="text-lg">
                <code data-command className="font-mono">
                  {o.command}
                </code>
              </p>
              <p className="text-sm text-muted-foreground" data-state>
                On {o.machine}, {state(o)}
              </p>
              {!o.finished && <StopButton id={shown.id} />}
              <h3 className="font-semibold">Output</h3>
              {o.skipped > 0 && (
                <p className="text-sm text-muted-foreground">
                  The first {o.skipped} bytes are left out. <code>ibx output {shown.id}</code>{" "}
                  prints all of it.
                </p>
              )}
              <Following o={o} />
            </>
          )}
        </section>
      )}
      {logged && (
        <section
          id="logged"
          aria-labelledby="logged-heading"
          data-logged={logged.run}
          className="grid gap-3 rounded-xl border bg-card p-4 [overflow-wrap:anywhere] lg:p-6"
        >
          <div className="flex items-center gap-3">
            <OutcomeDot outcome={logged.outcome} />
            <h2 id="logged-heading" className="text-lg font-semibold">
              In the log
            </h2>
          </div>
          <p className="text-lg">
            <code className="font-mono">{logged.command}</code>
          </p>
          <Summary run={logged} />
          {logged.checkout && <p className="text-sm text-muted-foreground">in {logged.checkout}</p>}
          <Chips run={logged} />
          {logged.reason && <p data-reason>Why there: {logged.reason}</p>}
          {logged.error && <p className="text-warn">ibx: {logged.error}</p>}
          {logged.segments.length > 0 && (
            <>
              <h3 className="font-semibold">Where the time went</h3>
              <Timing segments={logged.segments} wide />
              <PhaseNumbers segments={logged.segments} />
            </>
          )}
        </section>
      )}
    </div>
  )
}
