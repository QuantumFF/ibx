import { Tooltip, TooltipContent, TooltipTrigger } from "@ui-sdk/react/tooltip"
import { Info } from "lucide-react"
import type { ReactNode } from "react"

export function InfoTip({ id, name, children }: { id: string; name: string; children: ReactNode }) {
  return (
    <Tooltip toggleable>
      <TooltipTrigger
        id={id}
        aria-label={`About ${name}`}
        className="relative -my-1 inline-flex max-sm:after:absolute max-sm:after:-inset-2.5 size-6 shrink-0 items-center justify-center rounded-full text-muted-foreground outline-none hover:bg-accent hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring [&>svg]:size-3.5"
      >
        <Info aria-hidden="true" />
      </TooltipTrigger>
      <TooltipContent
        side="bottom"
        className="z-40 max-w-80 rounded-md border bg-popover px-3 py-2 text-sm text-popover-foreground shadow-xl"
      >
        {children}
      </TooltipContent>
    </Tooltip>
  )
}
