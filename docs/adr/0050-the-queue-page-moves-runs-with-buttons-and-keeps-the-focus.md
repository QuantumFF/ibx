# The Queue page moves Runs with buttons and keeps the focus

Story 102 asks that a person see the Queue ([ADR 0042](0042-each-machine-keeps-a-queue-of-the-runs-waiting-for-it.md)) in the dashboard ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)) and reorder it so urgent work goes first. The page `/queue` lists each Machine's Queue in order, and gives each Run its number, how long it has waited and why.

## Why a Run waits

`run.Queue` gives each entry a reason: the Chooser's `chooser.Availability` for that Machine, counting only the Runs ahead of this one in its Queue. A Run second behind a Machine with a Run limit of 1 reads "desk is full, with 1 Run going and 1 waiting ahead in its Queue, and a limit of 1 Run". The JSON under `/api/queue` carries the same reason. The page says once, beside the Machine's name, that it is full and how many Runs its limit allows, and a row gives a reason only when it is another one, such as too little free memory; the full reason is the title of the row's waiting time. `ibx queue` keeps its columns, since scripts and tests read the command as the last one.

## Moving

Each Run has three buttons: Move to first, Move up and Move down. Each posts the Run and the new number to `/api/queue/move`, which calls `run.MoveInQueue`, the function `ibx queue move` calls, as the actions of [ADR 0058](0058-the-dashboard-is-a-react-app-on-ui-sdk-with-shadcns-look-built-with-bun.md) do. A button reads the same with the keyboard, a pointer or a screen reader, and its hidden text names the command, its number and the Machine, so a list of "Move up" buttons can be told apart.

Each button's `id` names the action, the Machine and the Run, and each Run's row is keyed by the Run, so the focus stays on the moved Run's button after its row changes place. The status line then says where the Run went, such as "Moved make test up to number 1", or why the move failed.

A button that can't act, such as Move up on the first Run, stays in the page with `aria-disabled` instead of a plain `disabled` or being left out. A disabled or missing button would drop the focus to the page after the Run reaches the top, which is exactly when a keyboard user pressed it.

A Run waits in the Queue of every Machine that is full ([ADR 0042](0042-each-machine-keeps-a-queue-of-the-runs-waiting-for-it.md)), and a move puts it at that number in each of them, as in the terminal. The definition beside the page's heading says so.

## Considered options

- **Drag and drop.** Rejected because it needs a separate keyboard method anyway, and the buttons already serve both.
- **A number field per Run.** Rejected as the main control because it takes more keys for the common case of moving one place or to the front; `ibx queue move RUN POSITION` covers any number.
- **A form that posts to `/queue/move` and redirects back.** It worked without a script and kept one template while the pages were server-rendered. It went with the move to the React app, where the page needs JavaScript anyway.
