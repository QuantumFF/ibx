export type About = { text: string[]; options?: { label: string; does: string }[]; after?: string }

type Known = { name: string; label: string; help: (value: string) => string; about: About }

const inUse =
  "“In use” goes by the processor, not by the keyboard. This Machine counts as in use until its own work, without ibx's Runs, has stayed below 10% of the processor for 10 minutes."

function byChoice(help: Record<string, string>) {
  return (value: string) => help[value] ?? ""
}

export const groups: { title: string; settings: Known[] }[] = [
  {
    title: "When it takes Runs",
    settings: [
      {
        name: "only_when_idle",
        label: "Only when idle",
        help: byChoice({
          true: "Takes new Runs only after 10 quiet minutes.",
          false: "Takes new Runs even while this Machine is in use.",
        }),
        about: {
          text: [
            "Turn this on to keep new Runs off a computer you are working on. Runs already going carry on.",
            inUse,
            "The computer your agent works on ignores this setting while ibx can't reach any other Machine.",
          ],
        },
      },
      {
        name: "only_when_plugged_in",
        label: "Only when plugged in",
        help: byChoice({
          true: "Takes no new Runs on battery.",
          false: "Takes new Runs on battery too, which drains it faster.",
        }),
        about: {
          text: [
            "Runs already going carry on when you unplug the Machine.",
            "A Machine without a battery always counts as plugged in.",
          ],
        },
      },
      {
        name: "only_when_others_are_full",
        label: "Use other Machines first",
        help: byChoice({
          never: "Gets Runs like any other Machine.",
          "while in use": "While in use, gets a Run only if no other Machine has a free core.",
          always: "Gets a Run only if no other Machine has a free core.",
        }),
        about: {
          text: ["ibx normally sends a Run to the Machine with the most free cores."],
          after: inUse,
          options: [
            {
              label: "Never",
              does: "This Machine gets a Run whenever it has the most free cores.",
            },
            {
              label: "While in use",
              does: "While in use, it gets a Run only if no other Machine has a free core. Once idle, it gets Runs as under Never.",
            },
            {
              label: "Always",
              does: "Even when idle, it gets a Run only if no other Machine has a free core. Choose this for a slow computer, or one you want to keep free.",
            },
          ],
        },
      },
      {
        name: "not_while_running",
        label: "Not while these programs run",
        help: () => "Process names separated by commas, such as steam, blender.",
        about: {
          text: [
            "List programs that need the whole computer, such as a game. This Machine takes no new Runs while one of them is open.",
            "If one opens during a Run, ibx moves the Run to another Machine when the Project marks its command as safe to repeat. Any other Run carries on here at low priority.",
            "To find a program's exact name, run `ps -e -o comm` on this Machine while the program is open.",
          ],
        },
      },
    ],
  },
  {
    title: "Limits",
    settings: [
      {
        name: "run_limit",
        label: "Runs at once",
        help: (value) =>
          value === "none"
            ? "No fixed limit. ibx aims for at most one Run per core."
            : "Further Runs go to another Machine or wait.",
        about: {
          text: [
            "Set a limit if several Runs together make this Machine slow or fill its memory. 1 gives each Run the Machine to itself.",
            "Without a limit, this Machine is full at one Run per core. A Run that has waited too long, 2 minutes unless its Project says otherwise, may start here anyway. It never goes past a limit you set.",
          ],
        },
      },
      {
        name: "unattended_limit",
        label: "Stop unattended Runs after",
        help: () => "How long a Run goes on once nothing is waiting for its result.",
        about: {
          text: [
            "A Run is unattended when its agent stops waiting, or the computer that sent it goes to sleep or loses its connection.",
            "If the agent sends the same command again within this time, with no files changed, it picks the Run up where it is. After that ibx stops the Run.",
            "ibx keeps the output of a finished Run on this Machine for the same time.",
            "A change applies to Runs that start after you save.",
          ],
        },
      },
      {
        name: "low_priority",
        label: "Run at low priority",
        help: byChoice({
          never: "Runs get the same share of the processor as your own programs.",
          "while in use": "Runs that start while this Machine is in use give way to your programs.",
          always: "Runs always give way to your own programs.",
        }),
        about: {
          text: [
            "At low priority, your own programs get the processor and the disk first. A Run slows down only when they need them.",
          ],
          after: inUse,
          options: [
            {
              label: "Never",
              does: "Runs get a normal share, which can make the Machine feel slow while you use it.",
            },
            {
              label: "While in use",
              does: "ibx checks once, when a Run starts. That Run keeps its priority until it ends.",
            },
            { label: "Always", does: "Every Run starts at low priority, even on an idle Machine." },
          ],
        },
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
