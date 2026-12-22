import { Button } from "@ui-sdk/react/button"
import { Check, Copy } from "lucide-react"
import { useEffect, useState } from "react"
import { cn } from "./cn"
import { iconButton } from "./controls"

const shownFor = 2000

export function CopyButton({ id, name, text }: { id: string; name: string; text: () => string }) {
  const [copied, setCopied] = useState(false)
  useEffect(() => {
    if (!copied) {
      return
    }
    const timer = setTimeout(() => setCopied(false), shownFor)
    return () => clearTimeout(timer)
  }, [copied])
  const copy = async () => {
    await navigator.clipboard.writeText(text())
    setCopied(true)
  }
  return (
    <Button id={id} aria-label={`Copy ${name}`} className={cn(iconButton)} onClick={copy}>
      {copied ? <Check aria-hidden="true" className="text-ok" /> : <Copy aria-hidden="true" />}
      <span role="status" className="sr-only">
        {copied ? "Copied" : ""}
      </span>
    </Button>
  )
}
