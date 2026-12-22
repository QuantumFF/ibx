import { Link, useNavigate } from "@tanstack/react-router"
import { Button } from "@ui-sdk/react/button"
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "@ui-sdk/react/collapsible"
import { Field, FieldError, FieldLabel } from "@ui-sdk/react/field"
import { Input } from "@ui-sdk/react/input"
import { ChartScatter, ChevronDown, ListFilter, Search, SearchX, X } from "lucide-react"
import { type FormEvent, useState } from "react"
import type { Runs as Found, LoggedRun } from "./api.gen"
import { Legend, markLegend, RunDots } from "./charts"
import { cn } from "./cn"
import { button, Choice, control, primary, Segments } from "./controls"
import { count, dayOf, share, shortPath, span } from "./format"
import { useLive } from "./live"
import { KeptHead, KeptRow, LoggedRunHead, LoggedRunRow, longestOf, newestFirst } from "./logged"
import { useNow } from "./now"
import { Callout, card, Empty, Loading, PageHead } from "./ui"

export const searchFields = [
  "command",
  "machine",
  "checkout",
  "exit",
  "since",
  "until",
  "kind",
] as const

export type RunsSearch = Partial<Record<(typeof searchFields)[number], string>>

export function runsSearch(search: Record<string, unknown>): RunsSearch {
  const kept: RunsSearch = {}
  for (const name of searchFields) {
    const value = search[name]
    if (value !== undefined && value !== "") {
      kept[name] = String(value)
    }
  }
  return kept
}

const kinds = [
  { kind: undefined, label: "On a Machine" },
  { kind: "local", label: "Kept here" },
  { kind: "all", label: "All" },
]

function Kinds({ search }: { search: RunsSearch }) {
  return (
    <nav aria-label="Kind of Run" className="flex w-fit gap-0.5 rounded-lg border bg-card p-0.5">
      {kinds.map(({ kind, label }) => (
        <Link
          key={label}
          to="/runs"
          search={runsSearch({ ...search, kind })}
          activeOptions={{ exact: true, includeSearch: true }}
          aria-current={search.kind === kind ? "page" : undefined}
          className={cn(
            "rounded-md px-3 py-1.5 outline-none focus-visible:ring-[3px] focus-visible:ring-ring",
            search.kind === kind
              ? "bg-primary font-medium text-primary-foreground"
              : "text-muted-foreground hover:text-foreground",
          )}
        >
          {label}
        </Link>
      ))}
    </nav>
  )
}

const results = [
  { value: "", label: "Any result" },
  { value: "0", label: "Succeeded" },
  { value: "failed", label: "Failed" },
]

const recent = [
  { label: "Last hour", since: "1h" },
  { label: "24 hours", since: "24h" },
  { label: "7 days", since: "168h" },
  { label: "30 days", since: "720h" },
]

type Applied = { name: keyof Draft; label: string; value?: string }

type Draft = Record<(typeof searchFields)[number], string>

function draftOf(search: RunsSearch): Draft {
  return Object.fromEntries(searchFields.map((name) => [name, search[name] ?? ""])) as Draft
}

function misread(problem: string, value: string) {
  return problem !== "" && value !== "" && problem.startsWith(JSON.stringify(value))
}

function SearchForm({ search, found }: { search: RunsSearch; found?: Found }) {
  const navigate = useNavigate()
  const address = JSON.stringify(search)
  const [draft, setDraft] = useState({ address, fields: draftOf(search) })
  if (draft.address !== address) {
    setDraft({ address, fields: draftOf(search) })
  }
  const { fields } = draft
  const type = (name: keyof Draft, value: string) =>
    setDraft((d) => ({ ...d, fields: { ...d.fields, [name]: value } }))
  const go = (changed: Partial<Draft> = {}) => {
    navigate({ to: "/runs", search: runsSearch({ ...fields, ...changed }) })
  }
  const submit = (event: FormEvent) => {
    event.preventDefault()
    go()
  }
  const problem = found?.problem ?? ""
  const listed = results.some((r) => r.value === fields.exit)
  const preset = recent.some((r) => r.since === search.since)
  const typed = !results.some((r) => r.value === (search.exit ?? ""))
  const applied: Applied[] = [
    { name: "machine", label: "Machine", value: search.machine },
    {
      name: "checkout",
      label: "Checkout",
      value: search.checkout && shortPath(search.checkout),
    },
    { name: "since", label: "After", value: preset ? undefined : search.since },
    { name: "until", label: "Before", value: search.until },
    { name: "exit", label: "Exit code", value: typed ? search.exit : undefined },
  ]
  const chips = applied.filter((a) => a.value)
  const text = (name: "exit" | "since" | "until", label: string, placeholder: string) => (
    <Field
      invalid={misread(problem, search[name] ?? "")}
      className="grid min-w-0 content-start gap-1.5"
    >
      <FieldLabel className="text-xs text-muted-foreground">{label}</FieldLabel>
      <Input
        id={name}
        name={name}
        value={name === "exit" && listed ? "" : fields[name]}
        onValueChange={(value) => type(name, value)}
        placeholder={placeholder}
        autoComplete="off"
        className={control}
      />
      {misread(problem, search[name] ?? "") && (
        <FieldError match className="text-xs text-destructive">
          Not a time ibx can read
        </FieldError>
      )}
    </Field>
  )
  return (
    <search aria-label="Runs in the log">
      <form onSubmit={submit}>
        <Collapsible
          defaultOpen={typed || Boolean(search.until) || (Boolean(search.since) && !preset)}
          className={cn(card, "grid gap-3 p-3")}
        >
          <div className="flex items-center gap-2">
            <div className="relative min-w-24 flex-1">
              <Search
                aria-hidden="true"
                className="pointer-events-none absolute top-2.5 left-3 size-4 text-muted-foreground"
              />
              <Input
                id="command"
                name="command"
                type="search"
                aria-label="Command contains"
                placeholder="Search commands"
                value={fields.command}
                onValueChange={(value) => type("command", value)}
                className={cn(control, "pl-9 max-sm:pr-1")}
              />
            </div>
            <CollapsibleTrigger id="more-filters" className={cn(button, "max-sm:px-2.5")}>
              <ListFilter aria-hidden="true" />
              <span className="max-sm:sr-only">Filters</span>
              {chips.length > 0 && (
                <span className="rounded-full bg-primary px-1.5 text-xs leading-5 text-primary-foreground tabular-nums">
                  {chips.length}
                  <span className="sr-only"> in use</span>
                </span>
              )}
            </CollapsibleTrigger>
            <Button type="submit" className={cn(primary, "max-sm:px-3")}>
              Search
            </Button>
          </div>
          <CollapsiblePanel keepMounted className="grid gap-3 border-t pt-3 not-data-open:hidden">
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              <Field className="grid min-w-0 content-start gap-1.5">
                <FieldLabel className="text-xs text-muted-foreground">Machine</FieldLabel>
                <Choice
                  id="machine"
                  items={[
                    { value: "", label: "Any Machine" },
                    ...(found?.machines ?? []).map((m) => ({ value: m, label: m })),
                  ]}
                  value={fields.machine}
                  onChange={(machine) => go({ machine })}
                />
              </Field>
              <Field className="grid min-w-0 content-start gap-1.5 lg:col-span-2">
                <FieldLabel className="text-xs text-muted-foreground">Checkout</FieldLabel>
                <Choice
                  id="checkout"
                  items={[
                    { value: "", label: "Any Checkout" },
                    ...(found?.checkouts ?? []).map((c) => ({ value: c, label: shortPath(c) })),
                  ]}
                  value={fields.checkout}
                  onChange={(checkout) => go({ checkout })}
                />
              </Field>
              {text("since", "Started after", "2h, 2026-12-18 or 2026-12-18T14:00")}
              {text("until", "Started before", "2h, 2026-12-18 or 2026-12-18T14:00")}
              {text("exit", "Exit code", "any number")}
            </div>
          </CollapsiblePanel>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <Segments
              id="result"
              name="Result"
              items={results}
              value={listed ? fields.exit : null}
              onChange={(exit) => go({ exit })}
            />
            <ul aria-label="Started in the last" className="flex flex-wrap gap-1">
              {recent.map((r) => (
                <li key={r.since}>
                  <Button
                    id={`since-${r.since}`}
                    aria-pressed={search.since === r.since}
                    onClick={() =>
                      go({ since: search.since === r.since ? "" : r.since, until: "" })
                    }
                    className="h-8 rounded-full border border-transparent px-3 text-muted-foreground outline-none hover:bg-accent hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring aria-pressed:border-input aria-pressed:bg-accent aria-pressed:text-foreground"
                  >
                    {r.label}
                  </Button>
                </li>
              ))}
            </ul>
            {Object.keys(search).some((name) => name !== "kind") && (
              <Link
                id="clear-filters"
                to="/runs"
                search={runsSearch({ kind: search.kind })}
                className="ml-auto inline-flex h-8 items-center gap-1.5 rounded-md px-2 text-muted-foreground outline-none hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring [&>svg]:size-3.5"
              >
                <X aria-hidden="true" />
                Clear
              </Link>
            )}
          </div>
          {chips.length > 0 && (
            <ul aria-label="Filters in use" className="flex flex-wrap gap-2 border-t pt-3">
              {chips.map((a) => (
                <li key={a.name}>
                  <Button
                    id={`remove-${a.name}`}
                    onClick={() => go({ [a.name]: "" })}
                    className="flex h-8 items-center gap-1.5 rounded-full border border-input bg-accent pr-2.5 pl-3 text-xs outline-none hover:bg-secondary focus-visible:ring-[3px] focus-visible:ring-ring [&>svg]:size-3.5"
                  >
                    <span className="sr-only">Remove </span>
                    <span className="text-muted-foreground">{a.label}</span>
                    <span className="max-w-60 truncate font-medium">{a.value}</span>
                    <X aria-hidden="true" />
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </Collapsible>
      </form>
    </search>
  )
}

function Matched({ found }: { found: Found }) {
  const m = found.matched
  const figures = [
    { term: "Runs", value: m.runs.toLocaleString("en-GB") },
    { term: "Succeeded", value: m.runs ? `${share(m.runs - m.failed, m.runs)}%` : "–" },
    { term: "Median", value: m.runs ? span(m.median_ms) : "–" },
    { term: "Machine time", value: m.runs ? span(m.spent_ms) : "–" },
  ]
  return (
    <dl className="grid w-full grid-cols-[auto_auto_auto_auto] justify-between gap-x-3 sm:flex sm:w-auto sm:justify-start sm:gap-x-10">
      {figures.map((f) => (
        <div key={f.term} className="grid gap-0.5">
          <dt className="text-xs text-muted-foreground">{f.term}</dt>
          <dd className="leading-tight font-semibold tabular-nums sm:text-lg">{f.value}</dd>
        </div>
      ))}
    </dl>
  )
}

function Lasted({ runs, of }: { runs: LoggedRun[]; of: number }) {
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const newest = runs.length < of ? `newest ${runs.length} of ${of.toLocaleString("en-GB")}` : ""
  return (
    <section aria-label="How long Runs took" className="grid gap-3 border-t pt-3">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <h2 className="text-xs text-muted-foreground max-sm:hidden">
          How long each took{newest && `, ${newest}`}
        </h2>
        <Button
          id="show-lasted"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="flex w-full items-center gap-2 rounded-sm text-xs text-muted-foreground outline-none focus-visible:ring-[3px] focus-visible:ring-ring sm:hidden [&>svg]:size-4"
        >
          <ChartScatter aria-hidden="true" />
          How long each took{newest && `, ${newest}`}
          <ChevronDown aria-hidden="true" className={cn("ml-auto", open && "rotate-180")} />
        </Button>
        <div className={open ? "" : "max-sm:hidden"}>
          <Legend items={markLegend} />
        </div>
      </div>
      <div className={open ? "" : "max-sm:hidden"}>
        <RunDots runs={runs} open={(id) => navigate({ to: "/run", search: { id } })} />
      </div>
    </section>
  )
}

function byDay(runs: LoggedRun[], now: number) {
  const days: { day: string; runs: LoggedRun[] }[] = []
  for (const run of runs) {
    const day = dayOf(run.start, now)
    const last = days.at(-1)
    if (last?.day === day) {
      last.runs.push(run)
    } else {
      days.push({ day, runs: [run] })
    }
  }
  return days
}

const page = 100

function kindAsked(kind?: string) {
  return kind === "all" ? "" : (kind ?? "run")
}

export function Runs({ search }: { search: RunsSearch }) {
  const now = useNow()
  const address = JSON.stringify(search)
  const [shown, setShown] = useState({ address, n: page })
  const n = shown.address === address ? shown.n : page
  const live = useLive<Found>(
    `/api/runs?${new URLSearchParams({ ...search, kind: kindAsked(search.kind), n: String(n) })}`,
  )
  const found = live.data
  const runs = newestFirst(found?.found ?? [])
  const longest = longestOf(runs)
  const ran = runs.filter((r) => r.kind === "run")
  const kept = search.kind === "local"
  return (
    <>
      <PageHead title="Runs">
        <Kinds search={search} />
      </PageHead>
      <div className="grid gap-4">
        <SearchForm search={search} found={found} />
        {live.problem && (
          <Callout tone="bad" alert>
            <strong className="font-semibold">ibx couldn't read the log.</strong> {live.problem}
          </Callout>
        )}
        {found?.problem && (
          <Callout tone="bad" alert>
            {found.problem}
          </Callout>
        )}
        {!found && !live.problem && <Loading what="the log" rows={6} />}
        {found && !found.problem && (
          <section id="found" aria-label="Found Runs" className={cn(card, "@container")}>
            {runs.length === 0 ? (
              <Empty icon={SearchX} title="No Runs match">
                {Object.keys(search).length > 0 && "Clear a filter, or look further back."}
              </Empty>
            ) : (
              <>
                {ran.length > 1 && !kept && (
                  <div className="grid gap-4 border-b p-4 lg:p-5">
                    <Matched found={found} />
                    <Lasted runs={ran} of={found.matched.runs} />
                  </div>
                )}
                <div className="px-2 pt-4 pb-3 lg:px-3">
                  {kept ? <KeptHead /> : <LoggedRunHead />}
                  {byDay(runs, now).map(({ day, runs: of }) => (
                    <section key={day} aria-label={day}>
                      <h2 className="px-2 pt-4 pb-1 text-xs font-medium text-muted-foreground">
                        {day}
                      </h2>
                      <ul className="grid">
                        {of.map((run) =>
                          kept ? (
                            <KeptRow key={`${run.command}-${run.start}`} run={run} />
                          ) : (
                            <LoggedRunRow
                              key={`${run.run}-${run.start}`}
                              run={run}
                              now={now}
                              longest={longest}
                              byClock
                            />
                          ),
                        )}
                      </ul>
                    </section>
                  ))}
                  <div className="flex flex-wrap items-center justify-between gap-3 border-t px-2 pt-3 mt-3 text-muted-foreground">
                    <p>
                      {runs.length} of {count(found.matched.entries, "entry", "entries")}
                    </p>
                    {runs.length < found.matched.entries && (
                      <Button
                        id="show-more"
                        className={button}
                        onClick={() => setShown({ address, n: n + page })}
                      >
                        Show {Math.min(page, found.matched.entries - runs.length)} more
                      </Button>
                    )}
                  </div>
                </div>
              </>
            )}
          </section>
        )}
      </div>
    </>
  )
}
