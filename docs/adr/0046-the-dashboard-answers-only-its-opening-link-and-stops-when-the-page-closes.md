# The dashboard answers only its opening link and stops when the page closes

Listening, the secret and stopping will be replaced by [ADR 0057](0057-the-dashboard-is-a-background-service-that-paired-devices-reach-over-tailscale.md), and the page by [ADR 0058](0058-the-dashboard-is-a-react-app-on-ui-sdk-with-shadcns-look-built-with-bun.md).

Stories 96, 97 and 106 to 109 ask for one page that shows every Machine's load, state and current Runs and why ibx chose each Machine, that fits a phone and works by keyboard and screen reader, that answers only on the computer it runs on, and that stops when the person closes it. `ibx dashboard` serves that page from `internal/dashboard`.

## Listening

The server listens on `127.0.0.1` on a port the kernel picks, and never dials out ([ADR 0014](0014-ibx-connects-only-through-ssh.md)). `ibx dashboard` prints the opening link. When a display is set and standard input is a terminal, it also starts `xdg-open` with the link, so an agent or a test that runs plain `ibx dashboard` never gets a browser window. `ibx dashboard --open` starts `xdg-open` without a terminal, for app launchers ([ADR 0056](0056-a-launcher-opens-the-dashboard-through-a-flag-and-an-entry-ibx-writes.md)).

## Access checks live in one place

`dashboard.Access.Guard` wraps every route, static files and the API included, so pairing other devices later changes one function. It refuses with 403 a request:

- whose `Host` is not `127.0.0.1:<port>`, which stops DNS rebinding: a page on another site that points its own name at 127.0.0.1 still sends its own name;
- with an `Origin` other than the dashboard's own, or a `Sec-Fetch-Site` other than `same-origin` or `none` (`none` is a link opened from outside the browser);
- that changes something (any method but GET and HEAD) without the dashboard's own `Origin`;
- without the secret.

The secret is 32 random bytes in the opening link's `key` parameter. The first request with it gets an `HttpOnly`, `SameSite=Strict` cookie named for the port, and a redirect to the same address without the key, so the key leaves the address bar and the history. Later requests carry the cookie. Cookies don't separate ports, so a server that another user of the computer runs on 127.0.0.1 would receive the cookie if the person's browser opened one of its pages while the dashboard runs. ibx accepts that: the person would have to visit that page in the same browser during those minutes, and a computer shared with untrusted users is not what ibx is for ([ADR 0001](0001-general-tool-for-one-persons-machines.md)). Every answer sets `Content-Security-Policy: default-src 'self'`, `Referrer-Policy: same-origin` and `Cache-Control: no-store`. The referrer policy is `same-origin` rather than `no-referrer` because under `no-referrer` Chrome sends `Origin: null` with a form's POST, which the check above refuses; the page's own addresses never hold the key, so sending them to the dashboard itself gives nothing away.

## Stopping

The page holds a server-sent events stream at `/events`. The server counts open streams; when the count falls to zero it stops 5 seconds later unless a page connects again, which covers a reload. If nobody opens the link within 10 minutes it stops too, so a forgotten `ibx dashboard` doesn't stay behind. Closing a tab closes its connection, which ends the stream's request context at once.

## The page

Pages are Go `html/template` files embedded with `//go:embed`, with plain JavaScript and CSS in `web/static`. There is no build step and nothing from Node in ibx; the look and the ui-sdk components the pages use are in [ADR 0053](0053-the-dashboard-is-shadcn-on-black-with-ui-sdk-served-from-its-own-files.md). Each page is an entry in `newPages`: a path, a title, a template that defines the `live` block, and a function that loads its data from `Operations`. The layout adds the navigation from that list, so a new page is a template and an entry. A page's path has no trailing slash, such as `/machines` or `/queue`, and its route matches that path only; the forms of a page post to it or to paths under it, such as `/projects/settings`.

The same stream carries the page's `live` block, rendered on the server every 2 seconds and sent only when it changed. The script replaces the block, or only its parts that changed ([ADR 0053](0053-the-dashboard-is-shadcn-on-black-with-ui-sdk-served-from-its-own-files.md)), and puts the focus back on the element with the same `id`, so a control inside the block needs a stable `id` to keep the keyboard focus through an update. The first answer is a complete page, so it reads without JavaScript.

The layout is a sidebar of pages beside a panel of cards that wraps to the width, with a skip link, one `h1` per page, labelled sections and `aria-current` on the navigation.

Above the live block the layout has two parts the stream never redraws. The first is the status line, `#notice`: one polite status region on every page that says what the last action did, or why it failed, with `role="alert"` then. A page draws it from the answer to a form, or from the `notice` parameter of the address that a form's redirect leads to, and the browser focuses it when it holds text after a page load. A form the script sends in place writes its outcome there without a page load. The second is the `still` block, which a page fills by giving `still` in `newPages` and which a page load draws once: a search form, the form for adding a Machine, the settings editors. A form there keeps what the person types while the live block below it changes. A form inside the live block keeps it too: the script remembers the value of each field the person has changed, by its `id`, and puts it back after each update until a form is sent.

## The same operations as the terminal

`dashboard.Operations` is the small API the pages and the JSON routes under `/api/` use. `dashboard.On` implements it with the functions the terminal commands call: `run.Status`, `run.Queue` and `runlog.Read`. Later pages add methods there, beside the terminal command that calls the same function (story 110).

`run.Status` asks every Machine's helper for its report in parallel, as `ibx runs` does, and describes each Machine's state with `chooser.Availability`: the Chooser's own reason for leaving it out of a Run with no particular needs, or what room it has. `ibx status` prints the same thing in the terminal, and the browser tests compare the two.

Why ibx chose a Machine for a Run that is still going was only in the Sender's memory until the Run ended and was logged. The start request now carries the Chooser's reason and the Sender's name; the helper keeps them in the Run's request file and returns them with each Run in its report, so every Sender sees why a Run went where it did. Finished Runs show the reason from the Run log.

## Considered options

- **A long-lived server that every Sender shares.** Rejected because story 109 asks that nothing run in the background.
- **A port the person picks, or a fixed one.** Rejected because a fixed port clashes with other programs and tells other local pages where to look; the link carries the port anyway.
- **The secret in every request's address instead of a cookie.** Rejected because it stays in the history and must be added to every link and request the page makes.
- **The page renders JSON from the API in JavaScript.** Rejected because it needs the markup twice, once for the first answer and once in JavaScript; rendering the block on the server keeps one template.
- **Polling instead of a stream.** Rejected because the server would have to guess when the page closed from missing polls, and a backgrounded tab polls slowly.
