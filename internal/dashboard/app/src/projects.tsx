import { Link } from "@tanstack/react-router"
import { Button } from "@ui-sdk/react/button"
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "@ui-sdk/react/collapsible"
import { Field, FieldDescription, FieldError, FieldLabel } from "@ui-sdk/react/field"
import { Input } from "@ui-sdk/react/input"
import { Textarea } from "@ui-sdk/react/textarea"
import { ChevronLeft, ChevronRight, FolderGit2, Plus } from "lucide-react"
import { type FormEvent, useEffect, useRef, useState } from "react"
import { useAct, useFormAct } from "./act"
import { Trouble } from "./alerts"
import type {
  ChangePermission,
  Checkout,
  DeleteSecret,
  Permission,
  Project,
  ProjectSecret,
  SaveSettings,
  SetSecret,
} from "./api.gen"
import { cn } from "./cn"
import {
  action,
  button,
  control,
  field,
  footer,
  onward,
  primary,
  removal,
  Toggle,
  textLink,
} from "./controls"
import { count, date, homePath, known, projectName, sentence } from "./format"
import { useLive } from "./live"
import { Roster } from "./machines"
import { useTerminal } from "./terminal"
import { card, Empty, Loading, PageHead, Panel, Prose } from "./ui"

export type ProjectsSearch = { project?: string }

export function projectsSearch(search: Record<string, unknown>): ProjectsSearch {
  return search.project === undefined ? {} : { project: String(search.project) }
}

const standings: Record<string, string> = {
  saved: "Saved by ibx",
  approved: "Approved",
  waiting: "Waits for approval",
  none: "None",
}

function standingOf(c: Checkout) {
  return c.exists ? (standings[c.standing] ?? "Can't be read") : "None"
}

function SettingsForm({ checkout, id }: { checkout: Checkout; id: string }) {
  const send = useFormAct()
  const [busy, setBusy] = useState(false)
  const [refused, setRefused] = useState("")
  const [text, setText] = useState(checkout.settings)
  const [was, setWas] = useState(checkout.settings)
  const editor = useRef<HTMLTextAreaElement>(null)
  if (was !== checkout.settings) {
    setWas(checkout.settings)
    if (text === was) {
      setText(checkout.settings)
    }
  }
  const unsaved = text !== checkout.settings
  const discard = () => {
    if (editor.current) {
      editor.current.value = checkout.settings
      editor.current.focus()
    }
    setText(checkout.settings)
    setRefused("")
  }
  const save = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const settings = new FormData(e.currentTarget).get("settings")
    const request: SaveSettings = { checkout: checkout.root, settings: String(settings ?? "") }
    setBusy(true)
    const notice = await send("/api/projects/settings", request)
    setRefused(notice.problem ? notice.text : "")
    setBusy(false)
  }
  return (
    <form method="post" onSubmit={save} className="grid gap-3">
      <Field invalid={refused !== ""} className="grid gap-1.5">
        <FieldLabel htmlFor={`settings-${id}`} className="font-mono text-xs text-muted-foreground">
          ibx.toml
        </FieldLabel>
        <Textarea
          ref={editor}
          id={`settings-${id}`}
          name="settings"
          rows={Math.min(16, Math.max(6, checkout.settings.split("\n").length + 1))}
          spellCheck={false}
          defaultValue={checkout.settings}
          onInput={(e) => {
            setText(e.currentTarget.value)
            setRefused("")
          }}
          className={cn(field, "font-mono leading-relaxed md:text-[0.8125rem]")}
        />
        {refused && (
          <FieldError match role="alert" className="text-destructive [overflow-wrap:anywhere]">
            Not saved.{" "}
            <Prose
              text={sentence(
                refused
                  .replace(`${checkout.root}/ibx.toml: `, "")
                  .replace(/unknown setting (\S+)/, "unknown setting `$1`"),
              )}
            />
          </FieldError>
        )}
      </Field>
      <div className={footer}>
        <p role="status" className="mr-auto text-muted-foreground max-sm:w-full">
          {busy ? "Saving…" : unsaved ? "Unsaved changes" : ""}
        </p>
        {unsaved && !busy && (
          <Button id={`discard-settings-${id}`} className={button} onClick={discard}>
            Discard
          </Button>
        )}
        <Button
          id={`save-settings-${id}`}
          type="submit"
          className={primary}
          disabled={busy || !unsaved}
          focusableWhenDisabled
        >
          Save<span className="sr-only"> the settings of {checkout.root}</span>
        </Button>
      </div>
    </form>
  )
}

const columns =
  "md:grid md:grid-cols-[minmax(0,1.4fr)_9.5rem_minmax(0,1fr)_5rem] md:items-center md:gap-x-4"

function Place({ path }: { path: string }) {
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

function CheckoutRow({ checkout, id, only }: { checkout: Checkout; id: string; only: boolean }) {
  const waits = checkout.standing === "waiting"
  return (
    <li>
      <Collapsible defaultOpen={only}>
        <div className={cn("relative grid gap-1 px-4 py-3 max-md:pr-20 lg:px-5", columns)}>
          <h4 className="min-w-0" title={checkout.root}>
            <Place path={checkout.root} />
          </h4>
          <p className="flex flex-wrap gap-x-2 max-md:text-xs">
            <span className="text-muted-foreground md:hidden">ibx.toml</span>
            <span
              data-trust
              title={checkout.trust}
              className={waits ? "text-warn" : "text-muted-foreground"}
            >
              {waits ? (
                <Link
                  to="/approvals"
                  className="relative inline-flex items-center gap-0.5 rounded-sm underline-offset-4 outline-none hover:underline max-sm:after:absolute max-sm:after:-inset-3 focus-visible:ring-[3px] focus-visible:ring-ring"
                >
                  {standingOf(checkout)}
                  <ChevronRight aria-hidden="true" className="size-4" />
                </Link>
              ) : (
                standingOf(checkout)
              )}
            </span>
          </p>
          <p
            data-withheld
            title={checkout.withheld.join(", ")}
            className="flex min-w-0 gap-2 text-xs text-muted-foreground"
          >
            {checkout.withheld.length > 0 && (
              <>
                <span className="shrink-0 md:sr-only">Withheld Files</span>
                <span className="truncate font-mono">{checkout.withheld.join(", ")}</span>
              </>
            )}
          </p>
          <CollapsibleTrigger
            id={`edit-settings-${id}`}
            className={cn(
              action,
              "group justify-self-end md:-mr-2.5 max-md:absolute max-md:top-3 max-md:right-2",
            )}
          >
            <span className="group-aria-expanded:hidden">Edit</span>
            <span className="hidden group-aria-expanded:inline">Close</span>
            <span className="sr-only"> the settings of {checkout.root}</span>
          </CollapsibleTrigger>
          {checkout.problem && (
            <p className="col-span-full text-xs [overflow-wrap:anywhere] text-destructive">
              {sentence(checkout.problem)}
            </p>
          )}
        </div>
        <CollapsiblePanel keepMounted className="px-4 pb-4 not-data-open:hidden lg:px-5">
          <SettingsForm checkout={checkout} id={id} />
        </CollapsiblePanel>
      </Collapsible>
    </li>
  )
}

const folded = 8

function Checkouts({ project, index }: { project: Project; index: number }) {
  const [all, setAll] = useState(false)
  const waitingFirst = project.checkouts
    .map((checkout, at) => ({ checkout, at }))
    .toSorted(
      (a, b) =>
        Number(b.checkout.standing === "waiting") - Number(a.checkout.standing === "waiting"),
    )
  const hidden = all ? 0 : Math.max(0, waitingFirst.length - folded)
  return (
    <section aria-labelledby={`checkouts-${index}`} className={card}>
      <h3
        id={`checkouts-${index}`}
        className="px-4 pt-4 pb-1 text-[0.9375rem] font-semibold md:pb-3 lg:px-5"
      >
        Checkouts
      </h3>
      <div
        aria-hidden="true"
        className={cn("hidden border-b px-4 pb-2 text-xs text-muted-foreground lg:px-5", columns)}
      >
        <span>Folder</span>
        <span>ibx.toml</span>
        <span>Withheld Files</span>
      </div>
      <ul className="divide-y">
        {waitingFirst.slice(0, waitingFirst.length - hidden).map(({ checkout, at }) => (
          <CheckoutRow
            key={checkout.root}
            checkout={checkout}
            id={`${index}-${at}`}
            only={project.checkouts.length === 1}
          />
        ))}
      </ul>
      {hidden > 0 && (
        <p className="border-t px-2 py-1.5">
          <Button id={`all-checkouts-${index}`} className={action} onClick={() => setAll(true)}>
            Show {hidden} more
          </Button>
        </p>
      )}
    </section>
  )
}

function SecretForm({
  project,
  id,
  named,
  done,
}: {
  project: string
  id: number
  named: string
  done: () => void
}) {
  const send = useAct()
  const [busy, setBusy] = useState(false)
  const [filled, setFilled] = useState(false)
  const first = useRef<HTMLInputElement>(null)
  useEffect(() => first.current?.focus(), [])
  const check = (e: FormEvent<HTMLFormElement>) => {
    const data = new FormData(e.currentTarget)
    setFilled(Boolean(data.get("name")) && Boolean(data.get("value")))
  }
  const save = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const form = e.currentTarget
    const data = new FormData(form)
    const request: SetSecret = {
      project,
      name: String(data.get("name") ?? ""),
      value: String(data.get("value") ?? ""),
    }
    setBusy(true)
    setFilled(false)
    const value = form.elements.namedItem("value")
    if (value instanceof HTMLInputElement) value.value = ""
    const refused = (await send("/api/projects/secrets/set", request)).problem
    setBusy(false)
    if (!refused) done()
  }
  return (
    <form
      method="post"
      autoComplete="off"
      onInput={check}
      onSubmit={save}
      aria-label={named ? `Set the value of ${named}` : "Add a Project Secret"}
      className="grid gap-3 py-3"
    >
      {named ? (
        <input type="hidden" name="name" value={named} />
      ) : (
        <Field className="grid gap-1.5">
          <FieldLabel htmlFor={`secret-name-${id}`} className="text-xs text-muted-foreground">
            Name
          </FieldLabel>
          <Input
            ref={first}
            id={`secret-name-${id}`}
            name="name"
            required
            pattern="[A-Za-z_][A-Za-z0-9_]*"
            placeholder="API_TOKEN"
            autoCapitalize="off"
            spellCheck={false}
            className={cn(control, "font-mono")}
          />
        </Field>
      )}
      <Field className="grid gap-1.5">
        <FieldLabel htmlFor={`secret-value-${id}`} className="text-xs text-muted-foreground">
          {named ? (
            <>
              Value of <span className="font-mono">{named}</span>
            </>
          ) : (
            "Value"
          )}
        </FieldLabel>
        <Input
          ref={named ? first : undefined}
          id={`secret-value-${id}`}
          name="value"
          type="password"
          required
          autoComplete="new-password"
          className={control}
        />
        <FieldDescription className="text-xs text-muted-foreground">
          Goes to your keyring. ibx never shows it again.
        </FieldDescription>
      </Field>
      <div className={footer}>
        <Button id={`cancel-secret-${id}`} className={button} onClick={done}>
          Cancel
        </Button>
        <Button
          id={`save-secret-${id}`}
          type="submit"
          className={primary}
          disabled={busy || !filled}
          focusableWhenDisabled
        >
          Save<span className="sr-only"> the Project Secret</span>
        </Button>
      </div>
    </form>
  )
}

function PermissionItem({
  project,
  permission,
  terminal,
}: {
  project: string
  permission: Permission
  terminal?: boolean
}) {
  const send = useAct()
  const [busy, setBusy] = useState(false)
  const { machine, allowed, given } = permission
  const id = `permission-${project}-${machine}`
  const change = async (wanted: boolean) => {
    const request: ChangePermission = { project, machine }
    setBusy(true)
    await send(`/api/projects/permissions/${wanted ? "allow" : "withdraw"}`, request)
    setBusy(false)
  }
  return (
    <li data-permission={machine}>
      <Field className="flex min-h-12 items-center justify-between gap-3 py-2">
        <FieldLabel className="min-w-0 truncate font-medium">{machine}</FieldLabel>
        <span className="flex shrink-0 items-center gap-3">
          <span data-allowed={allowed} className="text-xs text-muted-foreground">
            {allowed ? `Allowed${known(given) ? ` ${date(given ?? "")}` : ""}` : "Not allowed"}
          </span>
          {(allowed || terminal) && (
            <Toggle
              id={id}
              on={allowed}
              readOnly={busy}
              onChange={(wanted) => void change(wanted)}
            />
          )}
        </span>
      </Field>
    </li>
  )
}

function Permissions({ project, index }: { project: Project; index: number }) {
  const terminal = useTerminal()
  return (
    <Panel id={`permissions-${index}`} title="Permissions">
      <p className="-mt-3 mb-2 text-xs text-muted-foreground">
        Machines that may get this Project's Withheld Files and Project Secrets. Turning one off
        deletes the copies there.
      </p>
      {project.machines.length === 0 ? (
        <p className="text-muted-foreground">The Pool has no Machines besides this computer.</p>
      ) : (
        <ul className="-mb-2 divide-y">
          {project.machines.map((m) => (
            <PermissionItem
              key={m.machine}
              project={project.id}
              permission={m}
              terminal={terminal}
            />
          ))}
        </ul>
      )}
      {terminal === false && project.machines.length > 0 && (
        <p className="mt-3 text-xs text-muted-foreground">
          To allow one, run{" "}
          <code className="font-mono text-foreground">ibx permission allow MACHINE</code> in a
          Checkout.
        </p>
      )}
    </Panel>
  )
}

function SecretItem({
  project,
  secret,
  give,
}: {
  project: string
  secret: ProjectSecret
  give?: () => void
}) {
  const send = useAct()
  const request: DeleteSecret = { project, name: secret.name }
  const commands = secret.commands.join(", ")
  return (
    <div className="flex min-h-12 items-center justify-between gap-3 py-2">
      <div className="grid min-w-0 gap-0.5">
        <code className="truncate font-mono text-[0.8125rem] font-medium">{secret.name}</code>
        <span className="truncate text-xs text-muted-foreground" title={commands}>
          for <span className="font-mono">{commands}</span>
        </span>
      </div>
      <span className="flex shrink-0 items-center gap-1">
        <span className={cn("text-xs", secret.saved ? "text-muted-foreground" : "text-warn")}>
          {secret.saved ? "Saved" : "Not saved"}
        </span>
        {secret.saved && (
          <Button
            id={`delete-secret-${project}-${secret.name}`}
            className={cn(removal, "-mr-2.5")}
            onClick={() => send("/api/projects/secrets/delete", request)}
          >
            Delete<span className="sr-only"> {secret.name}</span>
          </Button>
        )}
        {!secret.saved && give && (
          <Button
            id={`give-secret-${project}-${secret.name}`}
            className={cn(action, "-mr-2.5")}
            onClick={give}
          >
            Set value<span className="sr-only"> of {secret.name}</span>
          </Button>
        )}
      </span>
    </div>
  )
}

function Secrets({ project, index }: { project: Project; index: number }) {
  const terminal = useTerminal()
  const [giving, setGiving] = useState<string>()
  const form = (named: string) => (
    <SecretForm
      project={project.id}
      id={index}
      named={named}
      done={() => {
        setGiving(undefined)
        requestAnimationFrame(() => document.getElementById(`add-secret-${index}`)?.focus())
      }}
    />
  )
  return (
    <Panel
      id={`secrets-${index}`}
      title="Project Secrets"
      aside={
        terminal && (
          <Button
            id={`add-secret-${index}`}
            className={cn(action, "-my-2 -mr-2.5")}
            onClick={() => setGiving("")}
          >
            <Plus aria-hidden="true" />
            Add<span className="sr-only"> a Project Secret</span>
          </Button>
        )
      }
    >
      <p className="-mt-3 mb-2 text-xs text-muted-foreground">
        Kept in your keyring, and given only to the commands ibx.toml names.
      </p>
      {project.secrets_problem && (
        <p role="alert" className="text-destructive">
          {sentence(project.secrets_problem)}
        </p>
      )}
      {giving === "" && form("")}
      {project.secrets.length > 0 ? (
        <ul className="-mb-2 divide-y">
          {project.secrets.map((s) => (
            <li key={s.name} data-secret={s.name}>
              {giving === s.name ? (
                form(s.name)
              ) : (
                <SecretItem
                  project={project.id}
                  secret={s}
                  give={terminal ? () => setGiving(s.name) : undefined}
                />
              )}
            </li>
          ))}
        </ul>
      ) : (
        !project.secrets_problem &&
        giving === undefined && <p className="text-muted-foreground">ibx.toml names none.</p>
      )}
      {terminal === false && (
        <p className="mt-3 text-xs text-muted-foreground">
          To save one, run <code className="font-mono text-foreground">ibx secret set NAME</code> in
          a Checkout.
        </p>
      )}
    </Panel>
  )
}

function Detail({ project, index, shown }: { project: Project; index: number; shown: boolean }) {
  return (
    <section
      aria-labelledby={`project-${index}`}
      data-project={project.id}
      className={shown ? "grid gap-4" : "hidden"}
    >
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
        <h2 id={`project-${index}`} className="text-lg font-semibold" title={project.id}>
          {projectName(project.id)}
        </h2>
        <Link to="/runs" search={{ checkout: project.checkouts[0]?.root }} className={onward}>
          Runs<span className="sr-only"> of {projectName(project.id)}</span>
          <ChevronRight aria-hidden="true" />
        </Link>
      </div>
      <Checkouts project={project} index={index} />
      <div className="grid gap-4 xl:grid-cols-2">
        <Permissions project={project} index={index} />
        <Secrets project={project} index={index} />
      </div>
    </section>
  )
}

export function Projects({ search }: { search: ProjectsSearch }) {
  const live = useLive<Project[]>("/api/projects")
  const projects = live.data ?? []
  const asked = search.project !== undefined
  const chosen = projects.find((p) => p.id === search.project) ?? (asked ? undefined : projects[0])
  const only = projects.length === 1
  return (
    <>
      <PageHead title="Projects" inside={asked && !only} />
      <Trouble what="the Projects" live={live} />
      {!live.data && !live.problem && <Loading what="the Projects" />}
      {live.data?.length === 0 && (
        <section aria-label="Projects" className={card}>
          <Empty icon={FolderGit2} title="ibx knows no Projects yet">
            Run <code className="font-mono text-foreground">ibx project on</code> in a Checkout to
            add one.
          </Empty>
        </section>
      )}
      {projects.length > 0 && (
        <div className={cn("grid gap-4", !only && "lg:grid-cols-[12.5rem_minmax(0,1fr)] lg:gap-8")}>
          {!only && (
            <Roster chosen={asked} label="Projects">
              <ul className="grid gap-0.5">
                {projects.map((p) => {
                  const waits = p.checkouts.filter((c) => c.standing === "waiting").length
                  return (
                    <li key={p.id}>
                      <Link
                        id={`choose-${p.id}`}
                        to="/projects"
                        search={{ project: p.id }}
                        data-chosen={p === chosen}
                        aria-current={p === chosen ? "true" : undefined}
                        className="flex min-w-0 items-center gap-3 rounded-lg px-3 py-2.5 outline-none hover:bg-accent/60 focus-visible:ring-[3px] focus-visible:ring-ring focus-visible:ring-inset data-[chosen=true]:lg:bg-accent"
                      >
                        <span className="grid min-w-0 flex-1 gap-0.5">
                          <span className="truncate font-medium">{projectName(p.id)}</span>
                          <span className="truncate text-xs text-muted-foreground">
                            {count(p.checkouts.length, "Checkout", "Checkouts")}
                            {waits > 0 && <span className="text-warn">, {waits} to approve</span>}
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
          <div className={cn("min-w-0", !asked && !only && "max-lg:hidden")}>
            {!only && (
              <Link
                to="/projects"
                search={{}}
                className={cn(textLink, "mb-3 inline-flex items-center gap-1 lg:hidden")}
              >
                <ChevronLeft aria-hidden="true" className="size-4" />
                All Projects
              </Link>
            )}
            {asked && !chosen && (
              <section aria-label={search.project} className={card}>
                <Empty icon={FolderGit2} title={`ibx knows no Project ${search.project}`}>
                  <Link to="/projects" search={{}} className={cn(button, "mt-2")}>
                    All Projects
                  </Link>
                </Empty>
              </section>
            )}
            {projects.map((p, i) => (
              <Detail key={p.id} project={p} index={i} shown={p === chosen} />
            ))}
          </div>
        </div>
      )}
    </>
  )
}
