import { Button } from "@ui-sdk/react/button"
import { Field, FieldDescription, FieldLabel } from "@ui-sdk/react/field"
import { Input } from "@ui-sdk/react/input"
import { Textarea } from "@ui-sdk/react/textarea"
import { type FormEvent, useState } from "react"
import { useAct } from "./act"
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
import { when } from "./format"
import { LiveState, useLive } from "./live"
import { useTerminal } from "./terminal"

const button =
  "inline-flex h-8 w-fit items-center rounded-md border bg-input/30 px-3 text-sm font-medium outline-none hover:bg-input/50 focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-disabled:opacity-50"

const primary =
  "inline-flex h-9 w-fit items-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground outline-none hover:bg-primary/90 focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-disabled:opacity-50"

const field =
  "w-full min-w-0 rounded-md border border-input bg-input/30 px-3 py-1 text-base outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-invalid:border-destructive md:text-sm"

const section = "grid gap-4 rounded-xl border bg-card p-4 [overflow-wrap:anywhere] lg:p-6"

function NeedsTerminal({ what, command }: { what: string; command: string }) {
  return (
    <p className="text-muted-foreground">
      This dashboard started without an interactive terminal, so it doesn't {what}. To do that here,
      start <code>ibx dashboard</code> in an interactive terminal, or run <code>{command}</code> in
      one inside the Checkout.
    </p>
  )
}

function SettingsForm({ checkout, id }: { checkout: Checkout; id: string }) {
  const send = useAct()
  const [busy, setBusy] = useState(false)
  const [invalid, setInvalid] = useState(false)
  const save = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const settings = new FormData(e.currentTarget).get("settings")
    const request: SaveSettings = { checkout: checkout.root, settings: String(settings ?? "") }
    setBusy(true)
    setInvalid((await send("/api/projects/settings", request)).problem)
    setBusy(false)
  }
  return (
    <form method="post" onSubmit={save} className="grid gap-2">
      <Field invalid={invalid} className="grid gap-2">
        <FieldLabel htmlFor={`settings-${id}`}>
          Project settings in <code>{checkout.root}</code>
        </FieldLabel>
        <FieldDescription data-trust className="text-sm text-muted-foreground">
          {checkout.trust}
          {checkout.problem && `. ${checkout.problem}`}
        </FieldDescription>
        <Textarea
          id={`settings-${id}`}
          name="settings"
          rows={12}
          spellCheck={false}
          defaultValue={checkout.settings}
          className={`${field} font-mono`}
        />
      </Field>
      <Button
        id={`save-settings-${id}`}
        type="submit"
        className={primary}
        disabled={busy}
        focusableWhenDisabled
      >
        Save the settings
      </Button>
    </form>
  )
}

function SecretForm({ project, id }: { project: string; id: number }) {
  const send = useAct()
  const [busy, setBusy] = useState(false)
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
    const value = form.elements.namedItem("value")
    if (value instanceof HTMLInputElement) value.value = ""
    if (!(await send("/api/projects/secrets/set", request)).problem) form.reset()
    setBusy(false)
  }
  return (
    <form method="post" autoComplete="off" onSubmit={save} className="grid gap-3">
      <h4 className="font-semibold">Enter a Project Secret</h4>
      <p className="text-sm text-muted-foreground">
        ibx keeps it in your keyring and never shows it again.
      </p>
      <Field className="grid gap-2">
        <FieldLabel htmlFor={`secret-name-${id}`}>Name</FieldLabel>
        <Input
          id={`secret-name-${id}`}
          name="name"
          required
          pattern="[A-Za-z_][A-Za-z0-9_]*"
          spellCheck={false}
          className={`${field} h-9`}
        />
      </Field>
      <Field className="grid gap-2">
        <FieldLabel htmlFor={`secret-value-${id}`}>Value</FieldLabel>
        <Input
          id={`secret-value-${id}`}
          name="value"
          type="password"
          required
          autoComplete="new-password"
          className={`${field} h-9`}
        />
      </Field>
      <Button
        id={`save-secret-${id}`}
        type="submit"
        className={primary}
        disabled={busy}
        focusableWhenDisabled
      >
        Save the Project Secret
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
  const request: ChangePermission = { project, machine: permission.machine }
  const way = permission.allowed ? "withdraw" : "allow"
  const label = permission.allowed ? "Withdraw" : "Allow"
  return (
    <li
      data-permission={permission.machine}
      className="flex flex-wrap items-center justify-between gap-2 rounded-lg border px-4 py-3"
    >
      <span data-allowed={permission.allowed}>
        {permission.machine}:{" "}
        {permission.allowed
          ? `allowed${permission.given ? ` since ${when(permission.given)}` : ""}`
          : "not allowed"}
      </span>
      {(permission.allowed || terminal) && (
        <Button
          id={`permission-${project}-${permission.machine}`}
          className={button}
          onClick={() => send(`/api/projects/permissions/${way}`, request)}
        >
          {label}
          <span className="sr-only"> on {permission.machine}</span>
        </Button>
      )}
    </li>
  )
}

function SecretItem({ project, secret }: { project: string; secret: ProjectSecret }) {
  const send = useAct()
  const request: DeleteSecret = { project, name: secret.name }
  return (
    <li
      data-secret={secret.name}
      className="flex flex-wrap items-center justify-between gap-2 rounded-lg border px-4 py-3"
    >
      <span>
        <code>{secret.name}</code>: {secret.saved ? "saved" : "not saved"}, needed by{" "}
        {secret.commands.map((c, i) => (
          <span key={c}>
            {i > 0 && ", "}
            <code>{c}</code>
          </span>
        ))}
      </span>
      {secret.saved && (
        <Button
          id={`delete-secret-${project}-${secret.name}`}
          className={button}
          onClick={() => send("/api/projects/secrets/delete", request)}
        >
          Delete<span className="sr-only"> {secret.name}</span>
        </Button>
      )}
    </li>
  )
}

function ProjectSection({ project, index }: { project: Project; index: number }) {
  const terminal = useTerminal()
  return (
    <section aria-labelledby={`project-${index}`} data-project={project.id} className={section}>
      <h2 id={`project-${index}`} className="text-lg font-semibold">
        Project {project.id}
      </h2>
      <h3 className="font-semibold">Checkouts</h3>
      <ul className="grid gap-5">
        {project.checkouts.map((c, ci) => (
          <li key={c.root} className="grid gap-2">
            {c.withheld.length > 0 && (
              <p data-withheld className="text-sm text-muted-foreground">
                Withheld Files in <code>{c.root}</code>: {c.withheld.join(", ")}
              </p>
            )}
            <SettingsForm checkout={c} id={`${index}-${ci}`} />
          </li>
        ))}
      </ul>
      <h3 className="font-semibold">Permissions</h3>
      <p className="text-sm text-muted-foreground">
        A permission lets the Project's Withheld Files onto a Machine and gives its Project Secrets
        to Runs there. Withdrawing it deletes the copies.
      </p>
      {terminal === false && (
        <NeedsTerminal what="give permissions" command="ibx permission allow MACHINE" />
      )}
      {project.machines.length === 0 ? (
        <p>The Pool has no Machines besides this computer.</p>
      ) : (
        <ul className="grid gap-2">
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
      <h3 className="font-semibold">Project Secrets</h3>
      {project.secrets_problem && <p role="alert">{project.secrets_problem}</p>}
      {project.secrets.length > 0 ? (
        <ul className="grid gap-2">
          {project.secrets.map((s) => (
            <SecretItem key={s.name} project={project.id} secret={s} />
          ))}
        </ul>
      ) : (
        !project.secrets_problem && <p>The Project settings name no Project Secrets.</p>
      )}
      {terminal === false && (
        <NeedsTerminal what="save Project Secrets" command="ibx secret set NAME" />
      )}
      {terminal && <SecretForm project={project.id} id={index} />}
    </section>
  )
}

export function Projects() {
  const live = useLive<Project[]>("/api/projects")
  return (
    <div className="grid gap-5">
      <LiveState connection={live.connection} />
      {live.problem && <p role="alert">ibx couldn't read the Projects: {live.problem}</p>}
      {live.data?.length === 0 && (
        <p>
          ibx knows no Projects yet. Run <code>ibx project on</code> in a Checkout to add one.
        </p>
      )}
      {live.data?.map((p, i) => (
        <ProjectSection key={p.id} project={p} index={i} />
      ))}
    </div>
  )
}
