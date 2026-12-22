import { Button } from "@ui-sdk/react/button"
import { Field, FieldDescription, FieldLabel } from "@ui-sdk/react/field"
import { Switch, SwitchThumb } from "@ui-sdk/react/switch"
import { useState } from "react"
import { useAct } from "./act"
import type { SetAutomaticUpdates, Updates as State } from "./api.gen"
import { button, primary, section } from "./controls"
import { ago, when } from "./format"
import { LiveState, useLive } from "./live"
import { useNow } from "./now"

function AutomaticSwitch({ on }: { on: boolean }) {
  const act = useAct()
  const [asked, setAsked] = useState<{ on: boolean; was: boolean }>()
  const [changing, setChanging] = useState(false)
  if (asked && asked.was !== on) {
    setAsked(undefined)
  }
  const change = async (wanted: boolean) => {
    const request: SetAutomaticUpdates = { on: wanted }
    setAsked({ on: wanted, was: on })
    setChanging(true)
    const notice = await act("/api/updates/automatic", request)
    setChanging(false)
    if (notice.problem) {
      setAsked(undefined)
    }
  }
  return (
    <Field className="flex items-start justify-between gap-4">
      <div className="grid gap-1.5">
        <FieldLabel className="font-medium">Automatic updates</FieldLabel>
        <FieldDescription className="text-sm text-muted-foreground">
          Every 10 minutes, ibx looks for a newer build and installs it. Runs that are going carry
          on with the build that started them.
        </FieldDescription>
      </div>
      <Switch
        id="automatic-updates"
        checked={asked?.on ?? on}
        readOnly={changing}
        onCheckedChange={(wanted) => void change(wanted)}
        className="inline-flex h-6 w-11 shrink-0 items-center rounded-full border border-input bg-control/30 p-0.5 outline-none focus-visible:ring-[3px] focus-visible:ring-ring data-checked:border-primary data-checked:bg-primary"
      >
        <SwitchThumb className="block size-4.5 rounded-full bg-foreground transition-transform data-checked:translate-x-5 data-checked:bg-primary-foreground motion-reduce:transition-none" />
      </Switch>
    </Field>
  )
}

function Checked({ state }: { state: State }) {
  const now = useNow()
  if (!state.checked) {
    return <p data-checked-at>ibx hasn't looked for a newer build yet.</p>
  }
  return (
    <p data-checked-at>
      Last looked for a newer build{" "}
      <time dateTime={state.checked} title={when(state.checked)}>
        {ago(state.checked, now)}
      </time>
      .
    </p>
  )
}

function Installed({ state }: { state: State }) {
  const act = useAct()
  return (
    <section aria-labelledby="installed-heading" className={section}>
      <h2 id="installed-heading" className="text-lg font-semibold">
        ibx <span data-installed>{state.installed}</span>
      </h2>
      <p className="text-sm text-muted-foreground">
        <code>{state.program}</code>
        {state.updated && `, changed ${when(state.updated)}`}
      </p>
      {state.installed !== state.running && (
        <p data-restart className="rounded-md border border-warn/45 bg-warn/10 px-3 py-2">
          This dashboard still runs {state.running}. Start <code>ibx dashboard</code> again to use{" "}
          {state.installed}.
        </p>
      )}
      {state.refusal ? (
        <p data-refusal>No updates here: {state.refusal}.</p>
      ) : (
        <>
          <Checked state={state} />
          {state.problem && (
            <p
              data-update-problem
              className="rounded-md border border-destructive/45 bg-destructive/10 px-3 py-2"
            >
              That didn't work: {state.problem}
            </p>
          )}
          {state.skipping && (
            <p data-skipping>
              Automatic updates skip the build you went back from. Update now installs it again.
            </p>
          )}
          {state.unsigned && (
            <p data-unsigned>
              Nothing checked who built the last update, because ibx found no <code>gh</code> on its
              PATH.
            </p>
          )}
          <p className="flex flex-wrap gap-2">
            <Button
              id="update-now"
              className={primary}
              onClick={() => act("/api/updates/install", {})}
            >
              Update now
            </Button>
            {state.previous && (
              <Button
                id="roll-back"
                className={button}
                onClick={async () => {
                  if (!(await act("/api/updates/rollback", {})).problem) {
                    document.getElementById("update-now")?.focus()
                  }
                }}
              >
                Go back to {state.previous}
              </Button>
            )}
          </p>
        </>
      )}
    </section>
  )
}

export function Updates() {
  const live = useLive<State>("/api/updates")
  const state = live.data
  return (
    <div className="grid gap-5">
      <LiveState connection={live.connection} />
      {live.problem && <p role="alert">ibx couldn't read its updates: {live.problem}</p>}
      {state && <Installed state={state} />}
      {state && !state.refusal && (
        <section aria-label="Automatic updates" className={section}>
          <AutomaticSwitch on={state.automatic} />
        </section>
      )}
      <p className="text-muted-foreground">
        A new build is published after each change to ibx passes its checks. Your other Machines
        need no update: ibx copies its own build to them before a Run.
      </p>
    </div>
  )
}
