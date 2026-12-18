# The Queue page moves Runs with buttons and keeps the focus

Story 102 asks that a person see the Queue ([ADR 0042](0042-each-machine-keeps-a-queue-of-the-runs-waiting-for-it.md)) in the dashboard ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)) and reorder it so urgent work goes first. The page `/queue` lists each Machine's Queue in order, and gives each Run its number and why it waits.

## Why a Run waits

`run.Queue` gives each entry a reason: the Chooser's `chooser.Availability` for that Machine, counting only the Runs ahead of this one in its Queue. A Run second behind a Machine with a Run limit of 1 reads "desk is full, with 1 Run going and 1 waiting ahead in its Queue, and a limit of 1 Run". The JSON under `/api/queue` carries the same reason. `ibx queue` keeps its columns, since scripts and tests read the command as the last one.

## Moving

Each Run has three buttons: Move to first, Move up and Move down. They are submit buttons of one form that posts the Run and the new number to `/queue/move`, which calls `run.MoveInQueue`, the function `ibx queue move` calls, and answers with a redirect back to `/queue`. Without JavaScript the browser follows it and shows the new order. A button reads the same with the keyboard, a pointer or a screen reader, and its hidden text names the command, its number and the Machine, so a list of "Move up" buttons can be told apart.

The script sends the form with `fetch`, takes the `live` block out of the page the redirect returns, and puts it in place the way the live stream does, keeping the focus on the element with the same `id`. Each button's `id` names the action, the Machine and the Run, so the focus stays on the moved Run's button after its row changes place. The page's status line ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)) then says where the Run went, or why the move failed, as the answer's own status line says.

A button that can't act, such as Move up on the first Run, stays in the page with `aria-disabled` and `type="button"` instead of `disabled` or being left out. A disabled or missing button would drop the focus to the page after the Run reaches the top, which is exactly when a keyboard user pressed it.

A Run waits in the Queue of every Machine that is full ([ADR 0042](0042-each-machine-keeps-a-queue-of-the-runs-waiting-for-it.md)), and a move puts it at that number in each of them, as in the terminal. The page says so above the lists.

## Considered options

- **Drag and drop.** Rejected because it needs a separate keyboard method anyway, and the buttons already serve both.
- **A number field per Run.** Rejected as the main control because it takes more keys for the common case of moving one place or to the front; `ibx queue move RUN POSITION` covers any number.
- **A JSON route for moves that the script renders from.** Rejected for the same reason as rendering in JavaScript in ADR 0046: the form and the redirect keep one template and work without a script.
