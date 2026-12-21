# The dashboard is a React app on ui-sdk with shadcn's look, built with Bun

Not built yet. Once built, it replaces [ADR 0053](0053-the-dashboard-is-shadcn-on-black-with-ui-sdk-served-from-its-own-files.md) and the page parts of [ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md).

The stand-in dashboard copies shadcn's colours into hand-written CSS, and every feature hits a workaround: SVG charts and ui-sdk meters because the policy blocks inline styles, a partial-update diff in `live.js`, ui-sdk's button and select left out because they broke the forms. The person wants shadcn's real look and charts, and pages that are quick to add. The dashboard is now always running and reached from a phone ([ADR 0057](0057-the-dashboard-is-a-background-service-that-paired-devices-reach-over-tailscale.md)), which makes it the main way to drive ibx, so a frontend stack is worth what it costs.

## The stack

React, TypeScript, Vite and Tailwind v4, the stack T3 Code's frontend uses. Bun, pinned in `mise.toml` like Go, installs the packages and runs the build. ibx never runs JavaScript on the server, so Node isn't needed anywhere.

ui-sdk's React components handle every behaviour: focus, keyboard, dismissal, popups. shadcn's tokens and Tailwind class recipes style ui-sdk's parts, so the dark OLED look of ADR 0053 carries over. Charts use shadcn's chart component and tables use shadcn's table classes, because ui-sdk has neither. There's no base-ui or Radix: two behaviour libraries in one page would each handle focus and Escape their own way, and stacked popups would disagree. ui-sdk is in beta, so its version is pinned exactly and updated on purpose.

## Building and shipping

The built files are embedded in the binary with `//go:embed`, so a release is still one static file ([ADR 0013](0013-releases-are-static-files-on-github.md)) and the AUR package doesn't change ([ADR 0022](0022-the-aur-package-is-made-from-a-release.md)). They aren't committed. `scripts/setup-worktree`, `scripts/check` and the release job run `bun install --frozen-lockfile` and the build. A `go build` without them gives a binary whose dashboard says how to build it.

## Data

Each page reads JSON from `/api/`, served from `dashboard.Operations`. Live data arrives over the server-sent events stream, and actions are JSON requests. That's a few dozen operations, too few to need T3 Code's WebSocket RPC. The TypeScript types are generated from the Go types, and `scripts/check` fails when they're out of date. Two hand-written copies would drift, as cpa-usage-keeper's 1,312-line `types.ts` did.

The page now renders JSON in the browser, which ADR 0046 rejected because it needed the markup twice. With React the browser draws the markup once, and the first answer is a shell rather than a page that reads without JavaScript.

## Content Security Policy

`script-src 'self'` stays, so only the dashboard's own scripts run. Inline styles are allowed, because charts and positioned popups set `style` attributes. `frame-ancestors 'none'` is added.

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
