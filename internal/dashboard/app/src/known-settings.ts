type Known = { name: string; label: string; help: string }

export const groups: { title: string; settings: Known[] }[] = [
  {
    title: "When it takes Runs",
    settings: [
      {
        name: "only_when_idle",
        label: "Only when idle",
        help: "No new Runs while someone is using this Machine.",
      },
      {
        name: "only_when_plugged_in",
        label: "Only when plugged in",
        help: "No new Runs on battery.",
      },
      {
        name: "only_when_others_are_full",
        label: "Last choice",
        help: "Takes a Run only when no other Machine has a free core.",
      },
      {
        name: "not_while_running",
        label: "Not while these programs run",
        help: "Process names, separated by commas.",
      },
    ],
  },
  {
    title: "Limits",
    settings: [
      { name: "run_limit", label: "Runs at once", help: "Further Runs wait in its Queue." },
      {
        name: "unattended_limit",
        label: "Stop unattended Runs after",
        help: "How long a Run goes on after its Sender disconnects.",
      },
      {
        name: "low_priority",
        label: "Low priority",
        help: "Runs give way to everything else on this Machine.",
      },
    ],
  },
]

const labels = new Map(groups.flatMap((g) => g.settings.map((s) => [s.name, s.label])))

export function named(text: string) {
  return text.replace(/\b[a-z]+(?:_[a-z]+)+\b/g, (name) => {
    const label = labels.get(name)
    return label ? `“${label}”` : name
  })
}
