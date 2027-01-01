# The dashboard names commands by their Title and shows figures before prose

Agents send long commands, hundreds of characters or dozens of lines: a `cd` into the Checkout, exported variables, a heredoc, then the test that mattered. Shown whole, a few of them filled the Runs page and pushed the Machine, the result and the time off the screen. The person also asked for storage, for more charts, and for far less explanatory text.

## Titles and Kinds

`commandline.Title` reads a command with the same shell parser as the Offload List and gives the steps that do the work on one line: it leaves out `cd`, variables, `set` and other preparation, output redirections and pipes into `tail`, joins up to three steps and shortens the rest. Every list shows the Title, and the whole command is on the Run's page, folded when it is long. A command the parser can't read shows its first line.

`commandline.Kind` is shorter still, such as `go test` or `cargo build`. The Pool page groups its most common commands by it, because grouping by the whole command gave a list of commands that each ran once.

Both are worked out on the Sender when the page asks, and the log keeps the command as it was sent, so a better Title applies to old Runs too and `ibx log` prints the exact command.

## Storage

A Machine's report carries the disk that holds its Mirrors, from [ADR 0020](0020-machine-readings-come-from-one-place.md)'s readings, and the Mirrors from the helper's records with when each was last used ([ADR 0021](0021-the-helper-deletes-old-mirrors.md)). It doesn't say how large each Mirror is, because measuring one means walking a tree with `node_modules` in it, and the report is read every 2 seconds. The storage and memory meters turn amber at 90% and red at 97%, and the Pool's figure and the alert use the same two steps. The helper begins deleting Mirrors at 90%. The load meter never turns, because a busy Machine is what the Pool is for.

## Figures first

- A page starts with its state: figures, meters and badges. An explanation goes behind the information button beside the figure it explains, and a page has no introduction.
- A Machine's state is its badge. A sentence follows only when it says what the badge and the meters can't, such as which setting holds Runs off, because "can take Runs, with 10.6 of 32 cores free" beside the meters repeated them and, measured a moment apart, contradicted them.
- A Run that is going shows its Checkout and Sender on the Pool page, with the Chooser's reason behind the information button and on the Run's page. The reason quotes how much room each Machine had when the Run started, which reads as wrong beside the current meters.
- A setting named in a sentence shows its label, such as "Only when plugged in", though `ibx` prints its name.
- A link that leads on is white with an arrow, and grey is for text that does nothing.
- Charts answer a question a person has: whether Runs fail more than before, which Machine does the work and when, how long Runs take, where the time goes, and what stays on the Sender and why.
- A list and the thing chosen from it sit side by side on Machines and Projects, with the choice in the address, instead of every form on one long page. The list is a card like the ones beside it.

## Colour

The first palette gave each Machine, phase and outcome a saturated hue on pure black: 14 of them, as bright as each other. The person said it hurt to look at. Bright, saturated colour on black glows at its edges, and when everything is coloured nothing stands out. A Machine's orange also read as a warning.

- Greys carry the page. The lightest text is at 90% lightness, not white, because white on black has the same glow.
- One muted blue is for what a person can press, what is going and the data in charts. Amber means something may need the person, and red means something failed. Success has no colour beyond the small dot of a Machine that takes Runs.
- Raised surfaces get lighter instead of getting a shadow or a coloured edge.
- Colour never carries a meaning alone. An outcome has an icon and a word, a point in a chart has a shape, a failed bar is always at the bottom of its stack, standard error has a bar beside it, and each chart has a visually hidden table. Blue against red also survives the common kinds of colour blindness, which green against red doesn't.

## Charts

- Failed Runs sit on the baseline of a stacked bar, because only the series on the baseline can be compared from bar to bar.
- Machine time is a row of bars per Machine on one scale. Stacked, only the lowest Machine could be read, and each needed its own colour.
- How long Runs take is a point for the median and a bar up to the slowest 5%, one per hour or day. A line joined hours that had no Runs in between.
- The time of each step is a bar from a shared baseline instead of a slice of one bar.
- A date under an axis marks that day's midnight, and the days between two marks are always the same number.
- The chart above the list of Runs covers every Run that matches and the whole time asked for, not the 100 Runs the list begins with. Drawn from the list, it stayed the same from "24 hours" to "30 days" on a Sender with more than 100 Runs a day. The server leaves out a Run whose point would lie on a newer one with the same outcome, because a log holds thousands and a page gets them again whenever one is added. A failure is never hidden by a success.
- A failed or lost Run has its shape above its bar as well as its colour, because the two muted colours are close in a narrow bar.
- A figure has no small chart beside it when a full chart of the same numbers follows.

## One set of parts

Each page had grown its own card headings, form layouts and button sizes, so the same thing looked different from page to page. The Machines page is the pattern, and `ui.tsx`, `rows.tsx` and `controls.tsx` hold the parts:

- A Machine, a Project, a Run and the installed build open with `Head`: the name, its state, the main button on the right, and the figures below.
- Something a person sets is a `SettingRow`: the label and its help on the left, the control on the right, whether it is a setting, a Permission, a password or an SSH name.
- A Machine setting's help says what the value shown does, and changes with it before it is saved, because one fixed sentence under "Never", "While in use" and "Always" left a person guessing what each does. The information button beside the label explains every option, when to choose it, and what "in use" means.
- Lines between rows stop at the card's padding. A line from edge to edge divides groups, a block of code or the row of buttons at the end.
- Text that ibx shows as it is, such as output, a command or a file, sits in a black `code` block.
- Buttons and fields have one height, and a disabled button is grey whatever its colour was.
- A Machine that ibx didn't reach is "unavailable" everywhere, as its badge says.

## Considered options

- **Cutting long commands with CSS alone.** Rejected because the first hundred characters are usually the `cd` and the variables, so every row looked the same.
- **Asking the agent for a description of each Run.** Rejected because it needs every agent's hook to change and old Runs would have none.
- **Measuring each Mirror in the background.** Not done, because the free space and the last use already say when to act.
