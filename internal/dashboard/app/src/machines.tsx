import { Link, useNavigate } from "@tanstack/react-router"
import {
  AlertDialog,
  AlertDialogBackdrop,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@ui-sdk/react/alert-dialog"
import { Button } from "@ui-sdk/react/button"
import { ChevronLeft, ChevronRight, Pause, Play, Plus, Server, Trash2 } from "lucide-react"
import { type ReactNode, useRef } from "react"
import { useAct } from "./act"
import { AddMachine } from "./add-machine"
import type {
  MachineSettings,
  Pause as PauseRequest,
  Machine as Read,
  Readings,
  RemoveMachine,
} from "./api.gen"
import { cn } from "./cn"
import { button, destructive, primary, textLink } from "./controls"
import { count, homePath, size } from "./format"
import { useLive } from "./live"
import { Conditions, heldBack, StateBadge } from "./machine-row"
import { Gauge, Gauges } from "./meter"
import { useNow } from "./now"
import { usePool } from "./pool-context"
import { SettingsForm } from "./settings"
import {
  Badge,
  Callout,
  card,
  Empty,
  Loading,
  MachineName,
  Moment,
  PageHead,
  Panel,
  toneText,
} from "./ui"

export type MachinesSearch = { machine?: string; add?: string }

export function machinesSearch(search: Record<string, unknown>): MachinesSearch {
  return {
    ...(search.machine === undefined ? {} : { machine: String(search.machine) }),
    ...(search.add === undefined ? {} : { add: String(search.add) }),
  }
}

function PauseButton({ machine }: { machine: MachineSettings }) {
  const act = useAct()
  const request: PauseRequest = { machine: machine.name, paused: !machine.paused }
  const Icon = machine.paused ? Play : Pause
  return (
    <Button
      id={`${machine.paused ? "resume" : "pause"}-${machine.name}`}
      className={button}
      onClick={() => act("/api/machines/pause", request)}
    >
      <Icon aria-hidden="true" />
      {machine.paused ? "Resume" : "Pause"}
      <span className="sr-only"> {machine.name}</span>
    </Button>
  )
}

type Held = { going: number; waiting: number; mirrors: number }

function RemoveButton({
  machine,
  forget,
  held,
  offline = false,
  gone,
}: {
  machine: string
  forget: boolean
  held: Held
  offline?: boolean
  gone: () => void
}) {
  const going = !forget && held.going > 0
  const active = [
    held.going > 0 && `${count(held.going, "Run is", "Runs are")} going there`,
    held.waiting > 0 && `${count(held.waiting, "Run waits", "Runs wait")} for it`,
  ].filter(Boolean)
  const run = useAct()
  const trigger = useRef<HTMLButtonElement>(null)
  const removed = useRef(false)
  const remove = async () => {
    const request: RemoveMachine = { machine, forget }
    removed.current = !(await run("/api/machines/remove", request)).problem
    if (removed.current) {
      gone()
    }
  }
  const answer = forget ? `Forget ${machine}` : `Remove ${machine}`
  return (
    <AlertDialog pendingAnnouncement={`Removing ${machine}`}>
      <AlertDialogTrigger
        ref={trigger}
        id={`${forget ? "forget" : "remove"}-${machine}`}
        className={forget ? button : destructive}
        disabled={offline}
        focusableWhenDisabled
        onClick={() => {
          removed.current = false
        }}
      >
        {!forget && <Trash2 aria-hidden="true" />}
        {answer}
      </AlertDialogTrigger>
      <AlertDialogBackdrop className="fixed inset-0 z-40 bg-black/70" />
      <AlertDialogContent
        finalFocus={() => (removed.current ? document.getElementById("notice") : trigger.current)}
        className="fixed inset-0 z-50 m-auto grid h-fit w-[calc(100%-2rem)] max-w-md gap-4 rounded-xl border bg-popover p-6 text-popover-foreground shadow-2xl outline-none [overflow-wrap:anywhere]"
      >
        <AlertDialogTitle className="text-lg font-semibold">{answer}?</AlertDialogTitle>
        <AlertDialogDescription className="text-muted-foreground">
          {forget
            ? `ibx forgets ${machine} on this computer and leaves its Mirrors and helper on it.`
            : `ibx deletes ${held.mirrors > 0 ? `${count(held.mirrors, "Mirror", "Mirrors")} and its helper` : "its helper"} on ${machine}, and forgets the Machine on this computer.`}
        </AlertDialogDescription>
        {active.length > 0 && (
          <Callout tone="warn">
            <p id="active-runs">
              <strong className="font-semibold">{active.join(" and ")}.</strong>
              {going && ` ibx removes ${machine} once no Run is going: wait, or stop them first.`}
            </p>
          </Callout>
        )}
        <p className="flex flex-wrap justify-end gap-2">
          <AlertDialogClose className={button}>Keep {machine}</AlertDialogClose>
          <AlertDialogClose
            id="confirm-remove"
            value="confirm"
            action={remove}
            disabled={going}
            aria-describedby={going ? "active-runs" : undefined}
            className={destructive}
          >
            {answer}
          </AlertDialogClose>
        </p>
      </AlertDialogContent>
    </AlertDialog>
  )
}

function Leaving({
  does,
  effect,
  children,
}: {
  does: string
  effect: string
  children: ReactNode
}) {
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 p-4 lg:px-5">
      <div className="grid gap-0.5">
        <p className="font-medium">{does}</p>
        <p className="text-xs text-muted-foreground">{effect}</p>
      </div>
      {children}
    </li>
  )
}

function MirrorPlace({ checkout }: { checkout: string }) {
  const path = homePath(checkout)
  const cut = path.lastIndexOf("/")
  return (
    <>
      <span className="block truncate font-medium">{path.slice(cut + 1)}</span>
      <span className="block truncate text-xs text-muted-foreground">
        {path.slice(0, cut) || "/"}
      </span>
    </>
  )
}

function Mirrors({ machine, r }: { machine: string; r: Readings }) {
  const now = useNow()
  return (
    <Panel
      id={`storage-${machine}`}
      title="Storage"
      aside={
        r.disk_total > 0 && (
          <span className="text-muted-foreground">
            {size(r.disk_free)} free of {size(r.disk_total)}
          </span>
        )
      }
    >
      {r.mirrors.length === 0 ? (
        <p className="text-muted-foreground">No Mirrors yet. ibx makes one at the first Run.</p>
      ) : (
        <table className="w-full table-fixed">
          <thead className="border-b text-xs text-muted-foreground [&_th]:pb-2 [&_th]:font-normal">
            <tr>
              <th scope="col" className="text-left">
                {count(r.mirrors.length, "Mirror", "Mirrors")}
              </th>
              <th scope="col" className="w-20 text-right">
                Last used
              </th>
            </tr>
          </thead>
          <tbody className="divide-y">
            {r.mirrors.map((m) => (
              <tr key={m.checkout}>
                <td className="py-2 pr-4" title={m.checkout}>
                  <MirrorPlace checkout={m.checkout} />
                </td>
                <td className="py-2 text-right text-muted-foreground tabular-nums">
                  <Moment time={m.last_used} now={now} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Panel>
  )
}

function Detail({
  machine,
  read,
  waiting,
  shown,
  gone,
}: {
  machine: MachineSettings
  read?: Read
  waiting: number
  shown: boolean
  gone: () => void
}) {
  const r = read?.report
  const held = {
    going: read?.current.length ?? 0,
    waiting,
    mirrors: r?.mirrors.length ?? 0,
  }
  const why = read && !machine.unchangeable && read.badge.label !== "Full" ? heldBack(read) : ""
  return (
    <section
      data-machine={machine.name}
      aria-label={machine.name}
      className={shown ? "grid gap-4" : "hidden"}
    >
      <div className={cn(card, "grid gap-5 p-4 lg:p-5")}>
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="grid min-w-0 gap-1.5">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-lg leading-tight font-semibold">
                <MachineName name={machine.name} />
              </h2>
              {read && <StateBadge m={read} />}
              {machine.sender && <Badge>this computer</Badge>}
            </div>
            {why && <p className="text-xs [overflow-wrap:anywhere] text-muted-foreground">{why}</p>}
            {r && <Conditions r={r} />}
          </div>
          {!machine.unchangeable && <PauseButton machine={machine} />}
        </div>
        {r && (
          <div className="grid grid-cols-2 gap-x-6 gap-y-4 sm:grid-cols-4">
            <Gauges r={r} />
            {r.run_limit ? (
              <Gauge
                label="Runs"
                percent={r.slots_percent}
                value={String(r.going)}
                of={`of ${r.run_limit} allowed`}
                full={101}
              />
            ) : (
              <div className="grid content-start gap-1.5 text-xs">
                <span className="text-muted-foreground">Runs</span>
                <span className="font-medium tabular-nums">{r.going} going, no limit</span>
              </div>
            )}
          </div>
        )}
        {machine.unchangeable && (
          <Callout tone="bad">
            <p data-unchangeable>
              {machine.unchangeable.charAt(0).toUpperCase() + machine.unchangeable.slice(1)}
            </p>
          </Callout>
        )}
      </div>
      {!machine.unchangeable && <SettingsForm machine={machine} />}
      {r && <Mirrors machine={machine.name} r={r} />}
      {!machine.sender && (
        <ul className={cn(card, "divide-y")}>
          {machine.unchangeable && (
            <Leaving
              does="Forget it on this computer"
              effect="Works now. Its Mirrors and helper stay on it."
            >
              <RemoveButton machine={machine.name} forget held={held} gone={gone} />
            </Leaving>
          )}
          <Leaving
            does="Remove it and delete its Mirrors"
            effect={
              machine.unchangeable
                ? "Works once it answers again."
                : "Also deletes its helper and forgets it on this computer."
            }
          >
            <RemoveButton
              machine={machine.name}
              forget={false}
              held={held}
              offline={Boolean(machine.unchangeable)}
              gone={gone}
            />
          </Leaving>
        </ul>
      )}
    </section>
  )
}

const item =
  "flex min-w-0 items-center gap-3 rounded-lg px-3 py-2.5 outline-none hover:bg-accent/60 focus-visible:ring-[3px] focus-visible:ring-ring focus-visible:ring-inset data-[chosen=true]:lg:bg-accent"

export function Roster({
  chosen,
  label,
  children,
}: {
  chosen: boolean
  label: string
  children: ReactNode
}) {
  return (
    <nav
      aria-label={label}
      className={cn(card, "h-fit p-1.5 lg:sticky lg:top-6", chosen && "hidden lg:block")}
    >
      {children}
    </nav>
  )
}

export function Machines({ search }: { search: MachinesSearch }) {
  const navigate = useNavigate()
  const live = useLive<MachineSettings[]>("/api/machines/settings")
  const pool = usePool().data
  const machines = live.data ?? []
  const adding = search.add !== undefined
  const asked = search.machine !== undefined
  const chosen =
    machines.find((m) => m.name === search.machine) ?? (asked ? undefined : machines[0])
  const gone = () => navigate({ to: "/machines", search: {} })
  const readOf = (name: string) => pool?.machines.find((m) => m.name === name)
  const empty = live.data?.length === 0
  return (
    <>
      <PageHead title="Machines" inside={asked || adding}>
        {!adding && !empty && (
          <Link
            id="add-machine"
            to="/machines"
            search={{ add: "true" }}
            className={cn(button, asked && "max-lg:hidden")}
          >
            <Plus aria-hidden="true" />
            Add a Machine
          </Link>
        )}
      </PageHead>
      {live.problem && (
        <div className="mb-4">
          <Callout tone="bad" alert>
            <strong className="font-semibold">ibx couldn't read the Pool.</strong> {live.problem}
          </Callout>
        </div>
      )}
      {!live.data && !live.problem && <Loading what="the Machines" />}
      {empty && !adding && (
        <section aria-label="Machines" className={card}>
          <Empty icon={Server} title="The Pool has no Machines">
            <Link
              id="add-machine"
              to="/machines"
              search={{ add: "true" }}
              className={cn(primary, "mt-2")}
            >
              <Plus aria-hidden="true" />
              Add a Machine
            </Link>
          </Empty>
        </section>
      )}
      {live.data && (!empty || adding) && (
        <div className={cn("grid gap-4", !empty && "lg:grid-cols-[15rem_minmax(0,1fr)]")}>
          {!empty && (
            <Roster chosen={asked || adding} label="Machines in the Pool">
              <ul className="grid gap-0.5">
                {machines.map((m) => {
                  const read = readOf(m.name)
                  const here = !adding && m === chosen
                  return (
                    <li key={m.name}>
                      <Link
                        id={`choose-${m.name}`}
                        to="/machines"
                        search={{ machine: m.name }}
                        data-chosen={here}
                        aria-current={here ? "true" : undefined}
                        className={item}
                      >
                        <span className="grid min-w-0 flex-1 gap-0.5">
                          <MachineName name={m.name} className="font-medium" />
                          <span className="truncate pl-3.5 text-xs text-muted-foreground">
                            <span className={read && toneText[read.badge.tone]}>
                              {read?.badge.label ?? (m.paused ? "Paused" : "")}
                            </span>
                            {read &&
                              read.current.length > 0 &&
                              `, ${count(read.current.length, "Run", "Runs")}`}
                          </span>
                        </span>
                        <ChevronRight
                          aria-hidden="true"
                          className="size-4 shrink-0 text-muted-foreground lg:hidden"
                        />
                      </Link>
                    </li>
                  )
                })}
              </ul>
            </Roster>
          )}
          <div className={cn("min-w-0", !asked && !adding && "max-lg:hidden")}>
            {!empty && (
              <Link
                to="/machines"
                search={{}}
                className={cn(textLink, "mb-3 inline-flex items-center gap-1 lg:hidden")}
              >
                <ChevronLeft aria-hidden="true" className="size-4" />
                All Machines
              </Link>
            )}
            {adding && (
              <AddMachine added={(machine) => navigate({ to: "/machines", search: { machine } })} />
            )}
            {!adding && asked && !chosen && (
              <section aria-label={search.machine} className={card}>
                <Empty icon={Server} title={`The Pool has no Machine ${search.machine}`} />
              </section>
            )}
            {machines.map((m) => (
              <Detail
                key={m.name}
                machine={m}
                read={readOf(m.name)}
                waiting={pool?.queue.filter((q) => q.machine === m.name).length ?? 0}
                shown={!adding && m === chosen}
                gone={gone}
              />
            ))}
          </div>
        </div>
      )}
    </>
  )
}
