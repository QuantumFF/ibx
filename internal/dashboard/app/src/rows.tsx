import { Field, FieldDescription, FieldError, FieldLabel } from "@ui-sdk/react/field"
import type { ReactNode } from "react"
import { cn } from "./cn"

export const controlRow =
  "grid gap-x-6 gap-y-2.5 py-3.5 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center"

export const smallRow = "grid-cols-[minmax(0,1fr)_auto] items-center"

export const groupBox = "px-4 pt-4 pb-1 lg:px-5"

export function SettingRow({
  label,
  help,
  about,
  changed = false,
  problem,
  small = false,
  children,
}: {
  label: ReactNode
  help?: ReactNode
  about?: ReactNode
  changed?: boolean
  problem?: ReactNode
  small?: boolean
  children: ReactNode
}) {
  return (
    <Field invalid={Boolean(problem)} className={cn(controlRow, small && smallRow)}>
      <div className="grid min-w-0 gap-0.5">
        <span className="flex items-center gap-2">
          <FieldLabel className="font-medium">{label}</FieldLabel>
          {about}
          {changed && (
            <span className="size-1.5 rounded-full bg-brand" title="Not saved yet">
              <span className="sr-only">Not saved yet</span>
            </span>
          )}
        </span>
        {help && (
          <FieldDescription className="max-w-prose text-xs text-muted-foreground">
            {help}
          </FieldDescription>
        )}
        {problem && (
          <FieldError
            match
            role="alert"
            className="text-xs [overflow-wrap:anywhere] text-destructive"
          >
            {problem}
          </FieldError>
        )}
      </div>
      <div className="min-w-0 sm:justify-self-end">{children}</div>
    </Field>
  )
}

export function Group({
  id,
  title,
  about,
  aside,
  children,
}: {
  id: string
  title: string
  about?: string
  aside?: ReactNode
  children: ReactNode
}) {
  return (
    <section aria-labelledby={id} className={groupBox}>
      <div className="flex items-start justify-between gap-3">
        <div className="grid gap-0.5">
          <h2 id={id} className="text-[0.9375rem] font-semibold">
            {title}
          </h2>
          {about && <p className="text-xs text-muted-foreground">{about}</p>}
        </div>
        {aside}
      </div>
      {children}
    </section>
  )
}
