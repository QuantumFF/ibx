# Browser tests drive Chrome with chromedp and check with axe-core

The dashboard's tests ([ADR 0046](0046-the-dashboard-answers-only-its-opening-link-and-stops-when-the-page-closes.md)) run the real `ibx service run` and open it in a real browser, compare what the page shows with what `ibx status` prints, check accessibility automatically at a desktop and a phone width, and close the page to see that the server keeps running. `cmd/ibx/dashboard_test.go` holds them.

## The driver

`github.com/chromedp/chromedp` drives Chrome over the DevTools protocol from Go. It is a test dependency only, so it is not linked into ibx. It starts a headless Chrome from the computer: `IBX_TEST_CHROME` names one, or the test looks for `google-chrome`, `chromium` and similar names on `PATH`. GitHub's `ubuntu-latest` runner has Google Chrome, so CI needs no setup step. The test passes `--no-sandbox`, because Ubuntu's AppArmor rules can stop Chrome's sandbox in a runner, and the browser only opens the test's own page.

Without a browser the test is skipped, except when `CI` is set, where it fails, so CI can't pass by skipping it. A developer with Playwright's browsers installed can point `IBX_TEST_CHROME` at the `chrome` file in `~/.cache/ms-playwright`.

## Accessibility

`cmd/ibx/testdata/axe-core` holds `axe.min.js` from the axe-core npm package, with its MPL-2.0 licence. The test evaluates it in the page through DevTools, which the page's Content Security Policy doesn't block, runs the WCAG 2.x A and AA rules and the best-practice rules, and fails on any violation. It does this at 1280 and at 360 pixels wide, and at 360 it also fails when the page scrolls sideways. It presses Tab and Enter to check that the skip link moves the focus to the content.

To update axe-core, replace both files from the package's tarball on `registry.npmjs.org`.

## Considered options

- **Playwright.** Rejected because its Go port downloads its own Node driver and browsers at test time, and the official one is Node itself.
- **Chrome in a container, as the Machines are.** Rejected because with rootless Docker the container's `127.0.0.1` is not the Sender's, and the dashboard listens only there.
- **`go-rod/rod`.** Works much like chromedp; chromedp was chosen for its smaller dependency tree.
- **Fetching axe-core when the test runs.** Rejected because tests would then depend on the network and on whatever version was latest.
