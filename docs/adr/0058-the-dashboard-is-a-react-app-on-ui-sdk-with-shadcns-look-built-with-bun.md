# The dashboard is a React app on ui-sdk with shadcn's look, built with Bun

It replaces [ADR 0053](0053-the-dashboard-is-shadcn-on-black-with-ui-sdk-served-from-its-own-files.md) and the page parts of [ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md).

The stand-in dashboard copied shadcn's colours into hand-written CSS, and every feature hit a workaround: SVG charts and ui-sdk meters because the policy blocks inline styles, a partial-update diff in `live.js`, ui-sdk's button and select left out because they broke the forms. The person wants shadcn's real look and charts, and pages that are quick to add. The dashboard is now always running and reached from a phone ([ADR 0057](0057-the-dashboard-is-a-background-service-that-paired-devices-reach-over-tailscale.md)), which makes it the main way to drive ibx, so a frontend stack is worth what it costs.

## The stack

React, TypeScript, Vite and Tailwind v4, the stack T3 Code's frontend uses. Bun, pinned in `mise.toml` like Go, installs the packages and runs the build. ibx never runs JavaScript on the server, so Node isn't needed anywhere.

ui-sdk's React components handle every behaviour: focus, keyboard, dismissal, popups. shadcn's tokens and Tailwind class recipes style ui-sdk's parts, so the dark OLED look of ADR 0053 carries over. shadcn's dark theme draws a control's edge in white at 15% and its focus ring at half opacity, below the 3:1 that spec #64 asks of both, so `--input` is a solid grey that reaches 3:1 on the card, the panel and black, `--ring` is a lighter one drawn at full opacity, and a control's translucent fill moved to `--control`. Charts use shadcn's chart component and tables use shadcn's table classes, because ui-sdk has neither. There's no base-ui or Radix: two behaviour libraries in one page would each handle focus and Escape their own way, and stacked popups would disagree. ui-sdk is in beta, so its version is pinned exactly and updated on purpose.

## Building and shipping

The built files are embedded in the binary with `//go:embed`, so a release is still one static file ([ADR 0013](0013-releases-are-static-files-on-github.md)) and the AUR package doesn't change ([ADR 0022](0022-the-aur-package-is-made-from-a-release.md)). They aren't committed. `scripts/setup-worktree`, `scripts/check` and the release job run `bun install --frozen-lockfile` and the build. A `go build` without them gives a binary whose dashboard says how to build it.

## Data

Each page reads JSON from `/api/`, served from `dashboard.Operations`. Live data arrives over the server-sent events stream, and actions are JSON requests. That's a few dozen operations, too few to need T3 Code's WebSocket RPC. The TypeScript types are generated from the Go types, and `scripts/check` fails when they're out of date. Two hand-written copies would drift, as cpa-usage-keeper's 1,312-line `types.ts` did.

The page now renders JSON in the browser, which ADR 0046 rejected because it needed the markup twice. With React the browser draws the markup once, and the first answer is a shell rather than a page that reads without JavaScript.

A page has its path in two places: the app's routes, and the server's list of paths it answers with the shell, so a reload or a shared link opens that page.

### API types

The types the API sends are exported structs with `json` tags in `internal/dashboard/api`, and tygo, pinned as a `go tool`, writes them to `src/api.gen.ts`. They aren't the types of `run` or `helper`: tygo drops unexported and embedded structs without a word, and the helper's wire protocol shouldn't become the browser's contract by accident. An endpoint that already existed keeps its JSON, as `/api/queue` does through `api.Queued`, down to `null` for an empty Queue, which the Queue page reads as an empty list. `scripts/check` regenerates the file and fails when it differs, and `--fix` writes it.

The API sends durations as milliseconds in fields ending in `_ms`, and the page formats them and times like "5 min ago", so a relative time stays right between updates. The Pool reads two endpoints: `/api/pool` for the Machines, the Queue and the figures drawn from them, and `/api/stats?period=` for the Run log statistics, so choosing a period restarts only the statistics stream.

### Live data

One stream serves every page: `/events?api=<path>` streams the answer of a `GET` API path, so a page shows exactly what its endpoint gives and has nothing to fetch first. The server reloads it every 2 seconds and sends a `data` event only when its JSON changed. When loading fails it sends a `problem` event with the reason, and an empty one when the problem goes away; a `data` event can come with it, because some answers, such as the Queue when one Machine doesn't answer, are partial rather than missing. A path the stream doesn't know answers 404. The server counts these streams to stop when the last page closes ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)).

### Actions

An action is a `POST` of JSON under `/api/`, named after what it changes, such as `/api/queue/move`. Its request is an `api` type, so the page and the server share it through `src/api.gen.ts` like the data. `act` in `action.go` reads the request and runs the action: a request it can't read answers 400 and an action that fails answers 409, each with the reason as plain text, and success answers `api.Done`, the status line's text, such as "Moved make test up to number 1". The server writes that text because it knows what the action did; the page would only guess. The access guard's refusal is plain text too, so the page shows every failure the same way.

On the page, `useAct` posts the request, puts the answer on the status line, as a problem when it failed, and returns it, so a form can mark its field invalid or empty itself. A button runs it from `onClick` and returns its promise, so ui-sdk's `Button` stays busy and ignores presses until the answer arrives. The live stream then shows the change, so an action answers no data. Checking a Machine is the one request that reads rather than changes: it answers its own type through `ask`, which `act` is built on, because the stream has nothing to show for it.

Same-origin `fetch` sends the page's `Origin`, and the guard refuses a `POST` without it ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)), so an action needs no check of its own. A JSON body also needs a preflight from another site, which the server never answers.

An action keeps the focus where the person acted. A list item's React `key` and its controls' `id`s name the thing they act on, such as `move-up-<machine>-<run>`, so a reordered item moves with its focused button instead of being drawn again. A control that can't act is `disabled` with `focusableWhenDisabled`, which leaves it focusable with `aria-disabled`, as [ADR 0050](0050-the-queue-page-moves-runs-with-buttons-and-keeps-the-focus.md) explains. It dims its text or fill rather than the whole button, because the focus can stay on it, as on Move to first after the move, and a button drawn at half opacity draws its focus ring below 3:1.

### The terminal rule

[ADR 0051](0051-the-dashboard-gives-approvals-only-when-a-terminal-started-it.md) lets only a dashboard started in a terminal approve, give a permission, save a Project Secret or add a Machine. `GET /api/dashboard` answers `api.Dashboard`, whose `terminal` says whether a terminal started it, and `useTerminal` reads it. It can't change while the server runs, so a page reads it once instead of over the stream, and draws no such control until it knows. Without a terminal the page hides those controls and names the command to run. On the server, `inTerminal` wraps the action's handler and answers 403 with the refusal before `act` reads the request, so the page shows it like any other failure.

A `sudo` password travels only in the body of its action. It never goes in a URL, where history and the address bar would keep it, nor in the live JSON: the server keeps the question in memory, never the password. The server writes no request log. The field is uncontrolled, so a live update doesn't wipe what was typed, and a wrong password clears it for the next try.

### Layout and the status line

The layout draws the navigation, the skip link and the status line. A wide screen has a sidebar, and a phone has a bar along the bottom with the four pages used daily and the rest under More, where a thumb reaches it and the content keeps the width. Each page draws its own `h1`, since some put controls beside it. The layout holds the `/api/pool` stream for the counts on the navigation, the state of the connection and the pages that need the Machines, and closes it while the tab is hidden, so a forgotten tab's layout asks no Machine anything; each page's own stream stays open and keeps the dashboard running ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)).

The status line is a persistent `#notice` paragraph, `role="status"`, `role="alert"` for a problem, that floats over the page while it says something, so it is seen wherever the person has scrolled. It isn't ui-sdk's Toast, because a problem has to stay until the person dismisses it, removing a Machine moves the focus to it, and the browser tests read it. A success leaves after 12 seconds. A page writes to it through `useNotice`, and it clears when the page changes. ### Alerts

What needs the person, such as a waiting approval, a Machine that doesn't answer or storage that is nearly full, is in a tray behind the bell at the top of every page, not in banners. A banner pushed the page down on each visit, stood on one page while its cause concerned them all, and stayed as loud after it was read. The bell counts what holds now, coloured by the worst until the person opens the tray, and an alert leaves when its cause does. Each links to where it is settled. The tray also lists the last actions and their answers, so a status line that has gone can be read again.

`poolAlerts` works most of them out from the Pool the layout holds. A page adds one with `Trouble` when it can't read its own data, and shows it in place of its content only when it has nothing older to show. A refused form still says so at its field, and a page still says in plain text what is missing from it, such as the Queue of a Machine that doesn't answer.

### Refusals in a form

A form that shows a refusal at its field uses `useFormAct`, which leaves the refusal off the status line, so it isn't said twice.

Geist and Geist Mono come from npm and are built into the app, because the policy allows only the dashboard's own files and the page has to look the same on a phone.

### The period in the address

The Pool's period is the `period` search parameter, and the first period, 24 hours, has none: a route default would rewrite `/` to `/?period=24h`, so the page treats a missing period as the first one instead. The chip of the period the server counted carries `aria-current`, set by the page rather than by the router's match of the address, because `/?period=fortnight` shows the first period while its address matches no chip.

### Toolchain details

Routes are code, not files: TanStack's file routes generate a route file full of comments. The router reads and writes every search parameter as plain text, so `/runs?exit=3` asks `/api/runs` for exactly what `/api/log?exit=3` finds; TanStack's default parses `3` as JSON and writes it back as `"3"`. Vite and `tsc` run as `bun --bun`, since their scripts start Node through their shebang otherwise. Biome runs from the app's folder, which holds its `biome.json`. The build goes to `app/dist/build`, which isn't committed; `app/dist/placeholder.html` is, and the server answers every app page with it when there's no build, so a fresh clone builds and tests. The no-comments check reads `.ts`, `.tsx` and `.css` files, skips `node_modules` and `dist`, and exempts a file whose first line says `Code generated ... DO NOT EDIT.`.

## Content Security Policy

`script-src 'self'` stays, so only the dashboard's own scripts run. Inline styles are allowed, because charts and positioned popups set `style` attributes. `frame-ancestors 'none'` is added. `form-action 'self'` and `base-uri 'none'` stay though no page posts a form, so markup injected into the page can't send a form or resolve links elsewhere. The guard sets one policy for every answer.

## Tests

The browser tests stay on chromedp and axe-core ([ADR 0047](0047-browser-tests-drive-chrome-with-chromedp-and-check-with-axe-core.md)) and run against the built app. Go tests cover the JSON API. The no-comments check (`internal/nocomments`) extends to the TypeScript and CSS.

## CLIProxyAPI, later

A CLIProxyAPI usage section will live in ibx, as pages in this app with a store kept by the service, rather than in a separate program. It covers usage only; CLIProxyAPI's own management page stays its own. It isn't in this version.

## Considered options

- **Keep the server-rendered stack and restyle it.** Rejected because the workarounds above would stay.
- **templ, templUI and Tailwind's standalone binary.** No package manager, but templUI is smaller and younger than shadcn, and it doesn't match T3 Code, which the person wants the dashboard to resemble.
- **shadcn's own components on base-ui, with ui-sdk only where shadcn has nothing.** Rejected because of the two behaviour libraries.
- **Node instead of Bun.** Bun does both jobs as one pinned binary. It doesn't shrink the package tree, which is the same either way.
- **Committing the built files.** Rejected because generated bundles would show up in every diff that touches the UI.
- **CLIProxyAPI as a separate program, or one that shares a frontend kit with ibx.** Rejected because the person wants one dashboard. A shared kit would cost upkeep before a second program exists.
