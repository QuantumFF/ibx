import { Button } from "@ui-sdk/react/button"
import { Field, FieldDescription, FieldLabel } from "@ui-sdk/react/field"
import { CircleFadingArrowUp, RotateCcw } from "lucide-react"
import { useState } from "react"
import { useAct } from "./act"
import type { SetAutomaticUpdates, Updates as State } from "./api.gen"
import { cn } from "./cn"
import { button, primary, Toggle } from "./controls"
import { InfoTip } from "./info"
import { useLive } from "./live"
import { useNow } from "./now"
import { Badge, Callout, card, Fact, Loading, Moment, PageHead, Path } from "./ui"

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
    <Field className="flex items-center justify-between gap-4 border-t p-4 lg:px-5">
      <div className="grid gap-0.5">
        <FieldLabel className="font-medium">Automatic updates</FieldLabel>
        <FieldDescription className="text-xs text-muted-foreground">
          Installs a newer build within 10 minutes. Runs that are going carry on.
        </FieldDescription>
      </div>
      <Toggle
        id="automatic-updates"
        on={asked?.on ?? on}
        readOnly={changing}
        onChange={(wanted) => void change(wanted)}
      />
    </Field>
  )
}

function Build({ id }: { id: string }) {
  return <span className="inline-block max-w-full">{id}</span>
}

function Checked({ state }: { state: State }) {
  const now = useNow()
  if (!state.checked) {
    return <span data-checked-at>ibx hasn't looked for a newer build yet.</span>
  }
  return (
    <span data-checked-at>
      <Moment time={state.checked} now={now} />
    </span>
  )
}

function Installed({ state }: { state: State }) {
  const act = useAct()
  const now = useNow()
  const stale = state.installed !== state.running
  const newest = Boolean(state.checked) && !state.problem && !state.skipping && !state.refusal
  return (
    <section aria-labelledby="installed-heading" className={cn(card, "overflow-hidden")}>
      <div className="flex flex-wrap items-center gap-4 p-4 lg:p-5">
        <span className="grid size-10 shrink-0 place-items-center rounded-full border border-busy/45 bg-busy/10 text-busy">
          <CircleFadingArrowUp aria-hidden="true" className="size-5" />
        </span>
        <div className="grid min-w-0 flex-1 basis-52 gap-1">
          <p className="text-xs text-muted-foreground">Installed</p>
          <h2
            id="installed-heading"
            className="font-mono text-lg leading-tight font-semibold [overflow-wrap:anywhere]"
          >
            <span data-installed>{state.installed}</span>
          </h2>
          {newest && (
            <Badge tone="ok" dot>
              Newest build
            </Badge>
          )}
        </div>
        {!state.refusal && (
          <div className="flex flex-wrap gap-2">
            <Button
              id="update-now"
              className={newest || stale ? button : primary}
              onClick={() => act("/api/updates/install", {})}
            >
              {newest ? "Check and update" : "Update now"}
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
                <RotateCcw aria-hidden="true" />
                Go back to {state.previous}
              </Button>
            )}
          </div>
        )}
      </div>
      {(stale || state.problem || state.skipping || state.refusal) && (
        <div className="grid gap-2 px-4 pb-4 lg:px-5">
          {stale && (
            <Callout tone="warn">
              <p data-restart>
                This dashboard still runs <Build id={state.running} />. Start{" "}
                <code className="font-mono">ibx dashboard</code> again to use the installed build.
              </p>
            </Callout>
          )}
          {state.problem && (
            <Callout tone="bad">
              <p data-update-problem>The last update didn't work: {state.problem}</p>
            </Callout>
          )}
          {state.skipping && (
            <p data-skipping className="text-muted-foreground">
              Automatic updates skip the build you went back from. Update now installs it again.
            </p>
          )}
          {state.refusal && (
            <p data-refusal className="text-muted-foreground">
              No updates here: {state.refusal}.
            </p>
          )}
        </div>
      )}
      <dl className="grid gap-x-6 gap-y-4 border-t p-4 sm:grid-cols-3 lg:p-5">
        {!state.refusal && (
          <Fact term="Last looked for a newer build">
            <Checked state={state} />
          </Fact>
        )}
        {state.updated && (
          <Fact term="Updated">
            <Moment time={state.updated} now={now} />
          </Fact>
        )}
        <Fact term="Program">
          <span title={state.program}>
            <Path path={state.program} />
          </span>
        </Fact>
        {state.unsigned && (
          <Fact term="Build signature">
            <span data-unsigned className="inline-flex flex-wrap items-center gap-2">
              <Badge tone="warn">Not checked</Badge>
              <span className="text-muted-foreground">
                ibx found no <code className="font-mono">gh</code> on its PATH
              </span>
            </span>
          </Fact>
        )}
      </dl>
      {!state.refusal && <AutomaticSwitch on={state.automatic} />}
    </section>
  )
}

export function Updates() {
  const live = useLive<State>("/api/updates")
  const state = live.data
  return (
    <>
      <PageHead
        title={
          <span className="inline-flex items-center gap-2">
            Updates
            {state && !state.refusal && (
              <InfoTip id="about-updates" name="Updates">
                A new build is published after each change to ibx passes its checks. Your other
                Machines need no update: ibx copies its own build to them before a Run.
              </InfoTip>
            )}
          </span>
        }
      />
      <div className="grid gap-4">
        {live.problem && (
          <Callout tone="bad" alert>
            <strong className="font-semibold">ibx couldn't read its updates.</strong> {live.problem}
          </Callout>
        )}
        {!state && !live.problem && <Loading what="the updates" rows={1} />}
        {state && <Installed state={state} />}
      </div>
    </>
  )
}
