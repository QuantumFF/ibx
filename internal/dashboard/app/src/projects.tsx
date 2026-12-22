import { Link } from "@tanstack/react-router"
import { Button } from "@ui-sdk/react/button"
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "@ui-sdk/react/collapsible"
import { Field, FieldError, FieldLabel } from "@ui-sdk/react/field"
import { Input } from "@ui-sdk/react/input"
import { Textarea } from "@ui-sdk/react/textarea"
import { ChevronLeft, ChevronRight, FolderGit2, KeyRound, PencilLine } from "lucide-react"
import { type FormEvent, type RefObject, useRef, useState } from "react"
import { useAct, useFormAct } from "./act"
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
import { button, control, field, footer, onward, primary, smallButton, textLink } from "./controls"
import { count, projectName, sentence } from "./format"
import { InfoTip } from "./info"
import { useLive } from "./live"
import { Roster } from "./machines"
import { useNow } from "./now"
import { useTerminal } from "./terminal"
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
  Path,
} from "./ui"

export type ProjectsSearch = { project?: string }

export function projectsSearch(search: Record<string, unknown>): ProjectsSearch {
  return search.project === undefined ? {} : { project: String(search.project) }
}

const standings: Record<string, { tone: string; label: string }> = {
  saved: { tone: "ok", label: "Saved by ibx" },
  approved: { tone: "ok", label: "Approved" },
  waiting: { tone: "warn", label: "Waits for approval" },
  none: { tone: "idle", label: "No settings" },
}

function standingOf(c: Checkout) {
  if (!c.exists) {
    return { tone: "idle", label: "No settings" }
  }
  return standings[c.standing] ?? { tone: "bad", label: "Can't be read" }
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
            Not saved. {sentence(refused.replace(`${checkout.root}/ibx.toml: `, ""))}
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

function CheckoutRow({ checkout, id, only }: { checkout: Checkout; id: string; only: boolean }) {
  const standing = standingOf(checkout)
  return (
    <li>
      <Collapsible defaultOpen={only}>
        <div className="flex items-start gap-3 px-4 py-3.5 lg:px-5">
          <div className="grid min-w-0 flex-1 gap-1.5">
            <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
              <h3 className="min-w-0 font-medium [overflow-wrap:anywhere]" title={checkout.root}>
                <Path path={checkout.root} />
              </h3>
              <span data-trust title={checkout.trust}>
                <Badge tone={standing.tone} dot>
                  {standing.label}
                </Badge>
              </span>
              {checkout.standing === "waiting" && (
                <Link to="/approvals" className={cn(onward, "text-xs [&>svg]:size-3.5")}>
                  Review it
                  <ChevronRight aria-hidden="true" />
                </Link>
              )}
            </div>
            {checkout.problem && (
              <p className="text-xs [overflow-wrap:anywhere] text-destructive">
                {checkout.problem}
              </p>
            )}
            {checkout.withheld.length > 0 && (
              <p
                data-withheld
                className="flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground"
              >
                Withheld Files
                {checkout.withheld.map((file) => (
                  <code key={file} className="rounded border px-1.5 py-0.5 font-mono">
                    {file}
                  </code>
                ))}
              </p>
            )}
          </div>
          <CollapsibleTrigger id={`edit-settings-${id}`} className={cn(smallButton, "group")}>
            <PencilLine aria-hidden="true" className="group-aria-expanded:hidden" />
            <span className="group-aria-expanded:hidden">Edit</span>
            <span className="hidden group-aria-expanded:inline">Close</span>
            <span className="sr-only"> the settings of {checkout.root}</span>
          </CollapsibleTrigger>
        </div>
        <CollapsiblePanel keepMounted className="px-4 pb-4 not-data-open:hidden lg:px-5">
          <SettingsForm checkout={checkout} id={id} />
        </CollapsiblePanel>
      </Collapsible>
    </li>
  )
}

function SecretForm({
  project,
  id,
  form,
}: {
  project: string
  id: number
  form: RefObject<HTMLFormElement | null>
}) {
  const send = useAct()
  const [busy, setBusy] = useState(false)
  const [filled, setFilled] = useState(false)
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
    if (!(await send("/api/projects/secrets/set", request)).problem) form.reset()
    setBusy(false)
  }
  return (
    <form
      ref={form}
      method="post"
      autoComplete="off"
      onInput={check}
      onSubmit={save}
      aria-label="Save a Project Secret"
      className="mt-4 grid gap-3 border-t pt-4 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] sm:items-end"
    >
      <Field className="grid gap-1.5">
        <FieldLabel htmlFor={`secret-name-${id}`} className="text-xs text-muted-foreground">
          Name
        </FieldLabel>
        <Input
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
      <Field className="grid gap-1.5">
        <FieldLabel htmlFor={`secret-value-${id}`} className="text-xs text-muted-foreground">
          Value
        </FieldLabel>
        <Input
          id={`secret-value-${id}`}
          name="value"
          type="password"
          required
          autoComplete="new-password"
          className={control}
        />
      </Field>
      <Button
        id={`save-secret-${id}`}
        type="submit"
        className={cn(primary, "max-sm:w-full")}
        disabled={busy || !filled}
        focusableWhenDisabled
      >
        Save<span className="sr-only"> the Project Secret</span>
      </Button>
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
  const now = useNow()
  const request: ChangePermission = { project, machine: permission.machine }
  const way = permission.allowed ? "withdraw" : "allow"
  return (
    <li
      data-permission={permission.machine}
      className="flex min-h-13 items-center justify-between gap-3 py-2 sm:grid sm:content-start sm:justify-stretch sm:rounded-lg sm:border sm:p-3"
    >
      <div className="grid min-w-0 gap-0.5">
        <MachineName name={permission.machine} className="font-medium" />
        <span
          data-allowed={permission.allowed}
          className={cn("pl-3.5 text-xs", permission.allowed ? "text-ok" : "text-muted-foreground")}
        >
          {permission.allowed ? "Allowed" : "Not allowed"}
          {permission.allowed && permission.given && (
            <>
              {" "}
              <Moment time={permission.given} now={now} />
            </>
          )}
        </span>
      </div>
      {(permission.allowed || terminal) && (
        <Button
          id={`permission-${project}-${permission.machine}`}
          className={cn(smallButton, "w-24 sm:w-full")}
          onClick={() => send(`/api/projects/permissions/${way}`, request)}
        >
          {permission.allowed ? "Withdraw" : "Allow"}
          <span className="sr-only"> {permission.machine}</span>
        </Button>
      )}
    </li>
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
  return (
    <li data-secret={secret.name} className="flex min-h-13 items-center justify-between gap-3 py-2">
      <div className="grid min-w-0 gap-0.5">
        <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          <code className="truncate font-mono font-medium">{secret.name}</code>
          <Badge tone={secret.saved ? "ok" : "warn"}>{secret.saved ? "Saved" : "Not saved"}</Badge>
        </span>
        <span className="truncate text-xs text-muted-foreground" title={secret.commands.join(", ")}>
          for <span className="font-mono">{secret.commands.join(", ")}</span>
        </span>
      </div>
      {secret.saved && (
        <Button
          id={`delete-secret-${project}-${secret.name}`}
          className={cn(smallButton, "w-24")}
          onClick={() => send("/api/projects/secrets/delete", request)}
        >
          Delete<span className="sr-only"> {secret.name}</span>
        </Button>
      )}
      {!secret.saved && give && (
        <Button id={`give-secret-${project}-${secret.name}`} className={smallButton} onClick={give}>
          <KeyRound aria-hidden="true" />
          Set value<span className="sr-only"> of {secret.name}</span>
        </Button>
      )}
    </li>
  )
}

function Detail({ project, index, shown }: { project: Project; index: number; shown: boolean }) {
  const terminal = useTerminal()
  const form = useRef<HTMLFormElement>(null)
  const give = (secret: string) => {
    const name = form.current?.elements.namedItem("name")
    const value = form.current?.elements.namedItem("value")
    if (name instanceof HTMLInputElement && value instanceof HTMLInputElement) {
      name.value = secret
      value.value = ""
      value.focus()
      value.scrollIntoView({ block: "center" })
    }
  }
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
          {projectName(project.id)} Runs
          <ChevronRight aria-hidden="true" />
        </Link>
      </div>
      <Panel
        id={`permissions-${index}`}
        title="Permissions"
        aside={
          <InfoTip id={`about-permissions-${index}`} name="Permissions">
            A permission lets the Project's Withheld Files onto a Machine and gives its Project
            Secrets to Runs there. Withdrawing it deletes the copies.
          </InfoTip>
        }
      >
        {project.machines.length === 0 ? (
          <p className="text-muted-foreground">The Pool has no Machines besides this computer.</p>
        ) : (
          <ul className="-my-2 divide-y sm:my-0 sm:grid sm:grid-cols-[repeat(auto-fit,minmax(9.5rem,1fr))] sm:gap-3 sm:divide-y-0">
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
      </Panel>
      <Panel
        id={`secrets-${index}`}
        title="Project Secrets"
        aside={
          <InfoTip id={`about-secrets-${index}`} name="Project Secrets">
            ibx keeps a Project Secret in your keyring and never shows it again. The Project
            settings say which commands get it.
          </InfoTip>
        }
      >
        {project.secrets_problem && (
          <Callout tone="bad" alert>
            {project.secrets_problem}
          </Callout>
        )}
        {project.secrets.length > 0 ? (
          <ul className="-my-2 divide-y">
            {project.secrets.map((s) => (
              <SecretItem
                key={s.name}
                project={project.id}
                secret={s}
                give={terminal ? () => give(s.name) : undefined}
              />
            ))}
          </ul>
        ) : (
          !project.secrets_problem && (
            <p className="text-muted-foreground">The Project settings name none.</p>
          )
        )}
        {terminal && <SecretForm project={project.id} id={index} form={form} />}
      </Panel>
      <section aria-labelledby={`checkouts-${index}`} className={card}>
        <h2
          id={`checkouts-${index}`}
          className="border-b px-4 py-3 text-[0.9375rem] font-semibold lg:px-5"
        >
          Checkouts
        </h2>
        <ul className="divide-y">
          {project.checkouts.map((c, ci) => (
            <CheckoutRow
              key={c.root}
              checkout={c}
              id={`${index}-${ci}`}
              only={project.checkouts.length === 1}
            />
          ))}
        </ul>
      </section>
    </section>
  )
}

export function Projects({ search }: { search: ProjectsSearch }) {
  const live = useLive<Project[]>("/api/projects")
  const terminal = useTerminal()
  const projects = live.data ?? []
  const asked = search.project !== undefined
  const chosen = projects.find((p) => p.id === search.project) ?? (asked ? undefined : projects[0])
  const only = projects.length === 1
  return (
    <>
      <PageHead title="Projects" inside={asked && !only} />
      {live.problem && (
        <div className="mb-4">
          <Callout tone="bad" alert>
            <strong className="font-semibold">ibx couldn't read the Projects.</strong>{" "}
            {live.problem}
          </Callout>
        </div>
      )}
      {!live.data && !live.problem && <Loading what="the Projects" />}
      {terminal === false && projects.length > 0 && (
        <div className="mb-4">
          <Callout tone="warn">
            This dashboard started without an interactive terminal. To allow a Machine or save a
            Project Secret, run <code className="font-mono">ibx permission allow MACHINE</code> or{" "}
            <code className="font-mono">ibx secret set NAME</code> in a Checkout.
          </Callout>
        </div>
      )}
      {live.data?.length === 0 && (
        <section aria-label="Projects" className={card}>
          <Empty icon={FolderGit2} title="ibx knows no Projects yet">
            Run <code className="font-mono text-foreground">ibx project on</code> in a Checkout to
            add one.
          </Empty>
        </section>
      )}
      {projects.length > 0 && (
        <div className={cn("grid gap-4", !only && "lg:grid-cols-[15rem_minmax(0,1fr)]")}>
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
