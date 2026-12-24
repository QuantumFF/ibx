import { Button } from "@ui-sdk/react/button"
import { useAct } from "./act"
import { Trouble } from "./alerts"
import type { Device, RemoveDevice } from "./api.gen"
import { cn } from "./cn"
import { destructive } from "./controls"
import { useLive } from "./live"
import { useNow } from "./now"
import { controlRow, smallRow } from "./rows"
import { checkSession, useSession } from "./session"
import { Aside, Badge, card, Loading, Moment, PageHead } from "./ui"

function DeviceItem({ device, here }: { device: Device; here: boolean }) {
  const act = useAct()
  const now = useNow()
  const remove = async () => {
    const request: RemoveDevice = { id: device.id }
    const notice = await act("/api/devices/remove", request)
    if (here && !notice.problem) {
      await checkSession()
    }
  }
  return (
    <li data-device={device.id} className={cn(controlRow, smallRow, "px-4 lg:px-5")}>
      <div className="grid min-w-0 gap-0.5">
        <span className="flex flex-wrap items-center gap-x-3 gap-y-1 font-medium">
          {device.name}
          {here && <Badge tone="ok">This browser</Badge>}
        </span>
        <span className="text-xs text-muted-foreground">
          Paired <Moment time={device.paired} now={now} />, last used{" "}
          <Moment time={device.used} now={now} />
        </span>
      </div>
      <Button id={`remove-${device.id}`} className={destructive} onClick={remove}>
        Remove<span className="sr-only"> {device.name}</span>
      </Button>
    </li>
  )
}

export function Devices() {
  const live = useLive<Device[]>("/api/devices")
  const { device: own } = useSession()
  return (
    <>
      <PageHead title="Devices" />
      <div className="grid gap-4">
        <Aside>
          These browsers can do everything on this dashboard, such as approve commands. To add one,
          run <code className="font-mono text-foreground">ibx pair</code> in a terminal. One left
          unused for 30 days has to pair again.
        </Aside>
        <Trouble what="the Paired Devices" live={live} />
        {!live.data && !live.problem && <Loading what="the Paired Devices" rows={1} />}
        {live.data && (
          <ul aria-label="Paired Devices" className={cn(card, "divide-y")}>
            {live.data.map((d) => (
              <DeviceItem key={d.id} device={d} here={d.id === own} />
            ))}
          </ul>
        )}
      </div>
    </>
  )
}
