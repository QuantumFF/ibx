package main_test

import (
	"context"
	_ "embed"
	"fmt"

	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
	"github.com/chromedp/chromedp"
)

//go:embed testdata/axe-core/axe.min.js
var axeSource string

var browserNames = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "headless_shell"}

func browserPath(t *testing.T) string {
	t.Helper()
	if path := os.Getenv("IBX_TEST_CHROME"); path != "" {
		return path
	}
	for _, name := range browserNames {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	if os.Getenv("CI") != "" {
		t.Fatalf("CI runs the dashboard's browser tests, and none of %v is on PATH", browserNames)
	}
	t.Skipf("the dashboard's browser tests need Chrome or Chromium: put one of %v on PATH or name it in IBX_TEST_CHROME", browserNames)
	return ""
}

func openBrowser(t *testing.T) context.Context {
	t.Helper()
	options := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browserPath(t)), chromedp.NoSandbox, chromedp.WindowSize(1280, 900))
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), options...)
	t.Cleanup(cancelAllocator)
	browser, cancel := chromedp.NewContext(allocator)
	t.Cleanup(cancel)
	if err := chromedp.Do(browser); err != nil {
		t.Fatalf("starting the browser: %v", err)
	}
	ctx, cancelTimeout := context.WithTimeout(browser, 2*time.Minute)
	t.Cleanup(cancelTimeout)
	return ctx
}

type dashboardProcess struct {
	root string
	done chan error
}

var pairingLink = regexp.MustCompile(`https?://\S+/pair#\S+`)

func choosePort(t *testing.T, sender *harness.Sender, ibx string) {
	t.Helper()
	exit, out, stderr := run(t, sender.Command(ibx, "dirs"))
	config, _, ok := strings.Cut(strings.TrimPrefix(out, "config "), "\n")
	if exit != 0 || !ok {
		t.Fatalf("ibx dirs exited %d and printed %q\nstderr %q", exit, out, stderr)
	}
	if err := os.MkdirAll(config, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, config, "dashboard.json", fmt.Sprintf(`{"port": %d}`, freePort(t)))
}

func localAddress(t *testing.T, sender *harness.Sender, ibx string) string {
	t.Helper()
	_, out, _ := run(t, sender.Command(ibx, "service", "status"))
	return regexp.MustCompile(`http://\S+`).FindString(out)
}

func startService(t *testing.T, sender *harness.Sender, ibx string) *dashboardProcess {
	t.Helper()
	choosePort(t, sender, ibx)
	cmd := sender.Command(ibx, "service", "run")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	d := &dashboardProcess{root: localAddress(t, sender, ibx), done: make(chan error, 1)}
	ended := make(chan struct{})
	go func() {
		d.done <- cmd.Wait()
		close(ended)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-ended
	})
	waitForService(t, sender, ibx)
	return d
}

func waitForService(t *testing.T, sender *harness.Sender, ibx string) {
	t.Helper()
	waitUntil(t, "the dashboard's service to run", 20*time.Second, func() bool {
		_, out, _ := run(t, sender.Command(ibx, "service", "status"))
		return hasLine(out, "running yes")
	})
}

func inPlainTerminal(t *testing.T, sender *harness.Sender, ibx string, args ...string) (int, string) {
	t.Helper()
	cmd := sender.Command(ibx, args...)
	cmd.Env = append(cmd.Env, "DISPLAY=", "WAYLAND_DISPLAY=")
	exit, output, err := harness.StartInTerminal(t, cmd).Wait()
	if err != nil {
		t.Fatal(err)
	}
	return exit, output
}

func newPairingLink(t *testing.T, sender *harness.Sender, ibx string) string {
	t.Helper()
	exit, output := inPlainTerminal(t, sender, ibx, "dashboard")
	link := pairingLink.FindString(output)
	if exit != 0 || link == "" {
		t.Fatalf("ibx dashboard in a terminal exited %d and printed no pairing link:\n%s", exit, output)
	}
	return link
}

func startDashboard(t *testing.T, ctx context.Context, sender *harness.Sender, ibx string) *dashboardProcess {
	t.Helper()
	d := startService(t, sender, ibx)
	if err := chromedp.Do(ctx, chromedp.Navigate(newPairingLink(t, sender, ibx)), chromedp.WaitVisible(chromedp.ID("live-state"))); err != nil {
		t.Fatalf("pairing the browser: %v", err)
	}
	return d
}

func (d *dashboardProcess) page(path string) string {
	return d.root + path
}

type shownRun struct {
	Run     string `json:"run"`
	Command string `json:"command"`
	Reason  string `json:"reason"`
}

type shownMachine struct {
	Name  string     `json:"name"`
	State string     `json:"state"`
	Load  string     `json:"load"`
	Runs  []shownRun `json:"runs"`

	Local []shownLocal `json:"local"`
}

type shownLocal struct {
	Command string `json:"command"`
	Session string `json:"session"`
	Dir     string `json:"dir"`
	Reason  string `json:"reason"`
}

const readMachines = `[...document.querySelectorAll("[data-machine]")].map(m => ({
	name: m.dataset.machine,
	state: m.querySelector("[data-state]").title,
	load: m.textContent.match(/of \d+ cores/)?.[0] ?? "",
	runs: [...m.querySelectorAll("[data-run]")].map(r => ({
		run: r.dataset.run,
		command: r.querySelector("[data-command]").textContent,
		reason: r.querySelector("[data-reason]")?.title ?? "",
	})),
	local: [...m.querySelectorAll("[data-local]")].map(c => ({
		command: c.querySelector("[data-command]").textContent,
		session: c.querySelector("[data-session]").textContent,
		dir: c.querySelector("[data-dir]").title,
		reason: c.querySelector("[data-reason]")?.textContent.replace("Why here: ", "") ?? "",
	})),
}))`

func statusOf(t *testing.T, s *senderOnly) []shownMachine {
	t.Helper()
	exit, out, stderr := run(t, s.sender.Command(s.ibx, "status"))
	if exit != 0 {
		t.Fatalf("ibx status exited %d\nstderr %q", exit, stderr)
	}
	var machines []shownMachine
	for line := range strings.Lines(out) {
		fields := strings.Split(strings.TrimRight(line, "\n"), "\t")
		switch {
		case len(fields) == 3 && fields[0] != "":
			machines = append(machines, shownMachine{Name: fields[0], State: fields[1], Load: fields[2]})
		case len(fields) == 4 && fields[0] == "" && len(machines) > 0:
			last := &machines[len(machines)-1]
			last.Runs = append(last.Runs, shownRun{Run: fields[1], Command: fields[2], Reason: fields[3]})
		case len(fields) == 7 && fields[1] == "outside ibx" && len(machines) > 0:
			last := &machines[len(machines)-1]
			last.Local = append(last.Local, shownLocal{Command: fields[2], Session: fields[3], Dir: fields[4], Reason: fields[6]})
		default:
			t.Fatalf("ibx status printed a line it shouldn't: %q\nall of it:\n%s", line, out)
		}
	}
	return machines
}

type axeResult struct {
	Violations []struct {
		ID    string `json:"id"`
		Help  string `json:"help"`
		Nodes []struct {
			Target []string `json:"target"`
		} `json:"nodes"`
	} `json:"violations"`
}

func checkAccessibility(t *testing.T, ctx context.Context, width, height int64) {
	t.Helper()
	if err := chromedp.Do(ctx, chromedp.EmulateViewport(width, height), chromedp.Evaluate[chromedp.Void](axeSource)); err != nil {
		t.Fatalf("loading axe-core at %dx%d: %v", width, height, err)
	}
	result, err := chromedp.Run(ctx, chromedp.Evaluate[axeResult](`axe.run(document, {runOnly: {type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa", "best-practice"]}})`, chromedp.EvalAwaitPromise))
	if err != nil {
		t.Fatalf("checking the page at %dx%d: %v", width, height, err)
	}
	overflow, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`document.documentElement.scrollWidth > window.innerWidth`))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range result.Violations {
		t.Errorf("at %d pixels wide, axe found %s: %s at %v", width, v.ID, v.Help, v.Nodes)
	}
	if overflow {
		t.Errorf("at %d pixels wide, the page scrolls sideways", width)
	}
}

const controlContrast = `(id => {
	const rgba = c => {
		const x = document.createElement("canvas").getContext("2d")
		x.fillStyle = c
		x.fillRect(0, 0, 1, 1)
		return [...x.getImageData(0, 0, 1, 1).data]
	}
	const over = (fg, bg) => fg.slice(0, 3).map((v, i) => (v * fg[3] + bg[i] * (255 - fg[3])) / 255)
	const lum = c => c.slice(0, 3).map(v => v / 255).map(v => v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4).reduce((sum, v, i) => sum + v * [0.2126, 0.7152, 0.0722][i], 0)
	const ratio = (a, b) => (Math.max(lum(a), lum(b)) + 0.05) / (Math.min(lum(a), lum(b)) + 0.05)
	const control = document.getElementById(id)
	let host = control.parentElement
	while (rgba(getComputedStyle(host).backgroundColor)[3] < 255) host = host.parentElement
	const background = rgba(getComputedStyle(host).backgroundColor)
	const opacity = e => e === host ? 1 : getComputedStyle(e).opacity * opacity(e.parentElement)
	const dim = c => [...c.slice(0, 3), c[3] * opacity(control)]
	const edge = dim(rgba(getComputedStyle(control).borderTopColor))
	control.focus()
	const ring = dim(getComputedStyle(control).boxShadow.match(/[a-z]+\([^)]*\)/g).map(rgba).find(c => c[3] > 0))
	return {edge: ratio(over(edge, background), background), ring: ratio(over(ring, background), background)}
})`

type contrast struct {
	Edge float64 `json:"edge"`
	Ring float64 `json:"ring"`
}

func checkControlContrast(t *testing.T, ctx context.Context, id string) {
	t.Helper()
	got, err := chromedp.Run(ctx, chromedp.Evaluate[contrast](controlContrast+`("`+id+`")`))
	if err != nil {
		t.Fatalf("measuring %s: %v", id, err)
	}
	if got.Edge < 3 || got.Ring < 3 {
		t.Errorf("%s's edge has a contrast of %.2f and its focus ring %.2f against the card, want 3 or more", id, got.Edge, got.Ring)
	}
}

func shownTooltips(t *testing.T, ctx context.Context) []string {
	t.Helper()
	shown, err := chromedp.Run(ctx, chromedp.Evaluate[[]string](`[...document.querySelectorAll("[role=tooltip]")].filter(c => c.checkVisibility()).map(c => c.textContent)`))
	if err != nil {
		t.Fatal(err)
	}
	return shown
}

func choosePeriod(t *testing.T, ctx context.Context) {
	t.Helper()
	week := chromedp.CSS(`a[href="/?period=7d"]`)
	heading := chromedp.Text(chromedp.ID("activity-heading"))
	if err := chromedp.Do(ctx, chromedp.Click(week), chromedp.WaitVisible(chromedp.CSS(`a[href="/?period=7d"][aria-current]`))); err != nil {
		t.Fatalf("choosing 7 days: %v", err)
	}
	address, err := chromedp.Run(ctx, chromedp.Evaluate[string](`location.pathname + location.search`))
	if err != nil || address != "/?period=7d" {
		t.Errorf("after choosing 7 days the address is %q, want /?period=7d: %v", address, err)
	}
	waitUntil(t, "the chart to count every 4 hours", 10*time.Second, func() bool {
		said, err := chromedp.Run(ctx, heading)
		return err == nil && said == "Runs per 4 hours"
	})
	if err := chromedp.Do(ctx, chromedp.Reload(), chromedp.WaitVisible(chromedp.CSS(`a[href="/?period=7d"][aria-current]`))); err != nil {
		t.Fatalf("reloading: %v", err)
	}
	waitUntil(t, "the reloaded chart to count every 4 hours", 10*time.Second, func() bool {
		said, err := chromedp.Run(ctx, heading)
		return err == nil && said == "Runs per 4 hours"
	})
}

func TestTheDashboardShowsWhatTheTerminalReportsAndKeepsRunningWhenClosed(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	s := newSenderOnly(t)
	if exit, _, stderr := s.ibxRun(t, s.checkout, "true"); exit != 0 {
		t.Fatalf("the first Run exited %d\nstderr %q", exit, stderr)
	}
	sleep := uniqueSleep(t)
	s.start(t, sleep)
	waitUntil(t, "the Run to start", 30*time.Second, func() bool { return hostProcesses(t, sleep) != "" })
	s.sender.Pause(t, s.ibx)
	terminal := statusOf(t, s)
	if len(terminal) != 1 || len(terminal[0].Runs) != 1 || terminal[0].Runs[0].Command != sleep {
		t.Fatalf("ibx status reported %+v, want the Sender with the Run %q", terminal, sleep)
	}

	d := startDashboard(t, ctx, s.sender, s.ibx)
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page("/")), chromedp.WaitVisible(chromedp.CSS("[data-run]"))); err != nil {
		t.Fatalf("opening the dashboard: %v", err)
	}
	page, err := chromedp.Run(ctx, chromedp.Evaluate[[]shownMachine](readMachines))
	if err != nil {
		t.Fatalf("reading the dashboard: %v", err)
	}
	if len(page) != 1 {
		t.Fatalf("the page shows %+v, want one Machine", page)
	}
	want, got := terminal[0], page[0]
	if got.Name != want.Name || got.State != want.State || len(got.Runs) != 1 || got.Runs[0] != want.Runs[0] {
		t.Errorf("the page shows %+v, and ibx status reports %+v", got, want)
	}
	cores := regexp.MustCompile(`\d+ cores`)
	if g, w := cores.FindString(got.Load), cores.FindString(want.Load); g == "" || g != w {
		t.Errorf("the page shows the load %q, and ibx status reports %q", got.Load, want.Load)
	}

	if err := chromedp.Do(ctx, chromedp.KeyEvent("\t"), chromedp.KeyEvent("\r")); err != nil {
		t.Fatal(err)
	}
	if focused, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.activeElement.id`)); err != nil || focused != "content" {
		t.Errorf("Tab then Enter put the focus on %q, want the skip link to move it to the content: %v", focused, err)
	}

	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)

	if err := chromedp.Do(ctx, chromedp.EmulateViewport(1280, 900), chromedp.Click(chromedp.ID("about-waiting"))); err != nil {
		t.Fatal(err)
	}
	if shown := shownTooltips(t, ctx); len(shown) != 1 || !strings.HasPrefix(shown[0], "Runs in the Queue of a Machine that is full") {
		t.Errorf("pressing About Waiting shows the tooltips %q", shown)
	}

	id := want.Runs[0].Run
	if exit, _, stderr := run(t, s.sender.Command(s.ibx, "stop", id)); exit != 0 {
		t.Fatalf("ibx stop exited %d\nstderr %q", exit, stderr)
	}
	if err := chromedp.Do(ctx, chromedp.WaitNotPresent(chromedp.CSS("[data-run]")), chromedp.WaitVisible(chromedp.CSS(`[data-logged="`+id+`"]`))); err != nil {
		t.Fatalf("waiting for the page to show the stopped Run: %v", err)
	}
	if shown := shownTooltips(t, ctx); len(shown) != 1 || !strings.HasPrefix(shown[0], "Runs in the Queue of a Machine that is full") {
		t.Errorf("after a live update the page shows the tooltips %q, want About Waiting still open", shown)
	}

	undefined, err := chromedp.Run(ctx, chromedp.Evaluate[[]string](`[...document.querySelectorAll("[data-stat]")].filter(s => !s.querySelector("[aria-label^='About ']")).map(s => s.dataset.stat)`))
	if err != nil || len(undefined) > 0 {
		t.Errorf("the figures %q have no definition beside them: %v", undefined, err)
	}

	choosePeriod(t, ctx)
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page("/?period=fortnight"))); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "an unknown period to show the 24 hours the server counted", 10*time.Second, func() bool {
		said, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.getElementById("activity-heading")?.textContent ?? ""`))
		return err == nil && said == "Runs per hour"
	})
	marked, err := chromedp.Run(ctx, chromedp.Evaluate[[]string](`[...document.querySelectorAll('nav[aria-label="Period"] a')].map(a => a.textContent + " " + a.getAttribute("aria-current"))`))
	if want := []string{"24 hours page", "7 days null", "30 days null"}; err != nil || !slices.Equal(marked, want) {
		t.Errorf("with an unknown period the chips and their aria-current are %q, want %q for the 24 hours the server counted: %v", marked, want, err)
	}

	if err := chromedp.Cancel(ctx); err != nil {
		t.Fatalf("closing the browser: %v", err)
	}
	select {
	case err := <-d.done:
		t.Errorf("the dashboard stopped after its page closed: %v", err)
	case <-time.After(3 * time.Second):
	}
}
