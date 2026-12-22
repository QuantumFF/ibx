package main_test

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/commandline"
	"github.com/chromedp/chromedp"
)

func TestTheDashboardReadsStopsAndSearchesRuns(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	s := newSenderOnly(t)
	if exit, _, stderr := s.ibxRun(t, s.checkout, "echo earlier; exit 3"); exit != 3 {
		t.Fatalf("the first Run exited %d\nstderr %q", exit, stderr)
	}
	sleep := uniqueSleep(t)
	command := "echo progress; echo warning >&2; " + sleep
	s.start(t, command)
	waitUntil(t, "the Run to start", 30*time.Second, func() bool { return hostProcesses(t, sleep) != "" })
	id := runID(t, s, command)

	d := startDashboard(t, s.sender, s.ibx)
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page(t, "/run?"+url.Values{"id": {id}}.Encode())), chromedp.WaitVisible(chromedp.CSS("#stop"))); err != nil {
		t.Fatalf("opening the Run's page: %v", err)
	}
	output, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS("#output")))
	if err != nil || (output != "progress\nwarning" && output != "warning\nprogress") {
		t.Errorf("the page shows the output %q, want the Run's output so far: %v", output, err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)

	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS("#stop")), chromedp.WaitNotPresent(chromedp.CSS("#stop"))); err != nil {
		t.Fatalf("stopping the Run from the page: %v", err)
	}
	waitForNotice(t, ctx, "Stopped the Run "+id)
	waitUntil(t, "the Run to stop", 20*time.Second, func() bool { return hostProcesses(t, sleep) == "" })
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.CSS(`[data-logged="`+id+`"]`))); err != nil {
		t.Fatalf("waiting for the page to show the stopped Run from the log: %v", err)
	}
	waitUntil(t, "the page to say the Run finished with exit code 143 (stopped)", 20*time.Second, func() bool {
		state, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector("[data-state]")?.textContent ?? ""`))
		return err == nil && strings.Contains(state, "finished with exit code 143 (stopped)")
	})
	if reason, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS("[data-reason]"))); err != nil || !strings.Contains(reason, s.sender.Name+" is the only Machine in the Pool") {
		t.Errorf("the page gives the reason %q for the stopped Run: %v", reason, err)
	}

	if err := chromedp.Do(ctx, chromedp.Navigate(d.page(t, "/runs")),
		chromedp.WaitVisible(chromedp.CSS(`[data-logged="`+id+`"]`)),
		chromedp.Click(chromedp.CSS("#result-failed")),
		chromedp.WaitVisible(chromedp.CSS("#result-failed[aria-checked=true]")),
		chromedp.Click(chromedp.CSS("#more-filters")),
		chromedp.SetValue(chromedp.CSS("#command"), "echo"),
		chromedp.Click(chromedp.CSS("#machine")),
		chromedp.Click(chromedp.Search(`//*[@data-slot="select-item"][normalize-space()="`+s.sender.Name+`"]`)),
		chromedp.Click(chromedp.CSS(`button[type="submit"]`)),
		chromedp.WaitVisible(chromedp.CSS(`#found [data-logged]`))); err != nil {
		t.Fatalf("searching the Runs: %v", err)
	}
	title := commandline.Title(command)
	want := url.Values{"command": {"echo"}, "machine": {s.sender.Name}, "exit": {"failed"}}
	waitForFound(t, ctx, title, commandline.Title("echo earlier; exit 3"))
	if address := location(t, ctx); address.Path != "/runs" || address.Query().Encode() != want.Encode() {
		t.Errorf("the address after the search is %s, want /runs?%s", address, want.Encode())
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)

	if err := chromedp.Do(ctx, chromedp.Reload(), chromedp.WaitVisible(chromedp.CSS(`#found [data-logged]`))); err != nil {
		t.Fatalf("reloading the search: %v", err)
	}
	waitForFound(t, ctx, title, commandline.Title("echo earlier; exit 3"))
	if typed, err := chromedp.Run(ctx, chromedp.Evaluate[[]string](`[document.getElementById("command").value, document.querySelector("#result [aria-checked=true]").id, document.getElementById("machine").textContent]`)); err != nil || !slices.Equal(typed, []string{"echo", "result-failed", s.sender.Name}) {
		t.Errorf("after a reload the search shows %q, want the search in the address: %v", typed, err)
	}

	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS("#more-filters")), chromedp.SetValue(chromedp.CSS("#since"), "2026-01-02T03:04"), chromedp.SetValue(chromedp.CSS("#command"), "ech")); err != nil {
		t.Fatal(err)
	}
	if exit, _, stderr := s.ibxRun(t, s.checkout, "echo later; exit 4"); exit != 4 {
		t.Fatalf("the last Run exited %d\nstderr %q", exit, stderr)
	}
	waitForFound(t, ctx, commandline.Title("echo later; exit 4"), title, commandline.Title("echo earlier; exit 3"))
	if typed, err := chromedp.Run(ctx, chromedp.Evaluate[[]string](`["command", "since"].map(id => document.getElementById(id).value)`)); err != nil || !slices.Equal(typed, []string{"ech", "2026-01-02T03:04"}) {
		t.Errorf("after a live update the typed fields hold %q, want what was typed: %v", typed, err)
	}
}

const readFound = `[...document.querySelectorAll("#found [data-logged] [data-command]")].map(c => c.textContent)`

func waitForFound(t *testing.T, ctx context.Context, want ...string) {
	t.Helper()
	waitUntil(t, "the search to find "+strings.Join(want, ", "), 30*time.Second, func() bool {
		found, err := chromedp.Run(ctx, chromedp.Evaluate[[]string](readFound))
		return err == nil && slices.Equal(found, want)
	})
}

func location(t *testing.T, ctx context.Context) *url.URL {
	t.Helper()
	address, err := chromedp.Run(ctx, chromedp.Location())
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
