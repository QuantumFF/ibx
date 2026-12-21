# The dashboard is shadcn on black, with ui-sdk served from its own files

Replaced by [ADR 0058](0058-the-dashboard-is-a-react-app-on-ui-sdk-with-shadcns-look-built-with-bun.md): the dashboard is a React app, and the hand-written CSS, the copied ui-sdk files, the icon sprite and `scripts/vendor-dashboard-assets` are gone. The dark look carries over, and so does what the Pool page shows.

The person asked for a dashboard with a dark OLED theme, built with ui-sdk and shadcn, with rounded panels and cards, that shows everything useful about the Pool. The dashboard has no build step and nothing from Node ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)), and its Content Security Policy is `default-src 'self'`. Both rule out shadcn's React components and Tailwind, and loading anything from another site.

## The look comes from shadcn's tokens

`web/static/style.css` is written by hand from shadcn's dark neutral palette, in `oklch`: the same foregrounds, muted text, borders at a few percent of white, and corner radii. The page itself is pure black, so an OLED screen leaves it dark, and a rounded panel holds the content. The sidebar groups the pages under Now, History and Setup, from the `Group` of each entry in `newPages`. Every colour pair that carries text meets 4.5:1, which the browser tests check with axe-core ([ADR 0047](0047-browser-tests-drive-chrome-with-chromedp-and-check-with-axe-core.md)).

## ui-sdk is copied in, and only the parts the pages use

ui-sdk's web components can be hosted from a site's own folder. `scripts/vendor-dashboard-assets` downloads a pinned `@ui-sdk/web` from npm and copies `web.css`, its licence, and each listed component's file with every chunk it imports, into `web/static/ui-sdk`. A page that uses components names them in a `ui-components` meta tag from its template's `head` block, and `live.js` imports them only after it has noted the live block's HTML, so it compares the server's HTML and not the upgraded elements. The other pages fetch no script beyond `live.js`. Loading the components on every page held up each page's load event while some 30 small files arrived, and the browser tests lost the fields they were typing into when it fired. ui-sdk's own `web.js` loader is left out, because it would ask for components that aren't copied. The pages use `ui-meter` for every bar, such as a Machine's load and each share of Runs, and `ui-tooltip` for the definitions beside the Pool page's figures. `style.css` sets ui-sdk's `--ui-*` tokens to the shadcn colours, and its rules sit outside a layer, so they win over `web.css` without `!important`.

The same script builds `web/static/icons.svg`, a sprite of the Lucide icons the templates name, with Lucide's ISC licence beside it. To add a component or an icon, add its name to the script and run it again.

Other ui-sdk components were tried and left out:

- `ui-button` gives a button without a `type` the type `button`, which would stop the forms' default submit buttons from submitting.
- `ui-select` is not a native `select`, so the Runs search and the Machine settings would stop working without JavaScript, and the browser tests set those fields' values directly.
- A collapsible around a Machine's settings would hide the Save button that the tests and people look for.

## Bars and charts without inline styles

The policy blocks `style` attributes in the markup, so the server can't write a width. A meter's width comes from ui-sdk's script, which sets it through the CSS object model, and the policy allows that. The Runs chart and each Run's timing bar are inline SVG, whose sizes are geometry attributes. The chart's numbers are also in a visually hidden table.

## Updates replace only what changed

ui-sdk's elements keep their state, such as an open tooltip, on themselves. Replacing the whole live block every 2 seconds would close a tooltip while someone reads it. When every top-level element of the block has an `id` and the new block has the same ones in the same order, `live.js` replaces only those whose HTML from the server changed. Otherwise it replaces the whole block, as before. Focus and typed values stay as ADR 0046 describes.

## What the Pool page shows

The Pool page reads the Run log once per update, as it did for its recent Runs: `runlog.Read` decodes the whole log even with a limit. Everything the page works out from the log comes from that one read, for the period chosen with `?period=`; `gather` in `internal/dashboard/stats.go` lists it. Approvals are counted on every update too, because they only read files on the Sender.

Each Machine's card shows a badge, such as Taking Runs, Full or Holding off. `chooser.RoomOn` gives it from the same check as `chooser.Availability`, and `run.Status` carries it as `Room`, so the badge and the sentence beside it come from one answer. A Machine that ibx didn't reach is badged Unavailable, not Offline, because the reason may be something else, such as an ibx version it doesn't support, and `run.MachineStatus` gives that reason only as text, in the sentence beside the badge.

## Considered options

- **shadcn's React components with a Tailwind build.** Rejected because ibx has no build step and nothing from Node.
- **Loading ui-sdk from ui-sdk.dev.** Rejected because the policy allows only the dashboard's own files, the dashboard should work offline, and the page would run whatever that site served.
- **Copying ui-sdk's whole browser folder.** Rejected because it is 1.5 MB in every ibx binary, while the two components the pages use need about 170 KB.
- **Morphing the DOM attribute by attribute.** Rejected because ui-sdk's elements write their own attributes, and a morph would remove them.
- **Caching the Run log between updates.** Not done because one read per update is what the page already cost.
