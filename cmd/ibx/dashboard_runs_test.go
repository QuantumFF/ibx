package main_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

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
	if err != nil || (output != "progress\nwarning\n" && output != "warning\nprogress\n") {
		t.Errorf("the page shows the output %q, want the Run's output so far: %v", output, err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)

	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS("#stop")), chromedp.WaitNotPresent(chromedp.CSS("#stop"))); err != nil {
		t.Fatalf("stopping the Run from the page: %v", err)
	}
	waitUntil(t, "the Run to stop", 20*time.Second, func() bool { return hostProcesses(t, sleep) == "" })
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.CSS(`[data-logged="`+id+`"]`))); err != nil {
		t.Fatalf("waiting for the page to show the stopped Run from the log: %v", err)
	}
	waitUntil(t, "the page to say the Run finished with exit code 143 (stopped)", 20*time.Second, func() bool {
		state, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector("[data-state]")?.textContent ?? ""`))
		return err == nil && strings.Contains(state, "finished with exit code 143 (stopped)")
	})

	if err := chromedp.Do(ctx, chromedp.Navigate(d.page(t, "/runs")),
		chromedp.SetValue(chromedp.CSS("#exit"), "failed"),
		chromedp.SetValue(chromedp.CSS("#command"), "echo"),
		chromedp.SetValue(chromedp.CSS("#machine"), s.sender.Name),
		chromedp.Submit(chromedp.CSS("#command")),
		chromedp.WaitVisible(chromedp.CSS(`[data-logged="`+id+`"]`))); err != nil {
		t.Fatalf("searching the Runs: %v", err)
	}
	found, err := chromedp.Run(ctx, chromedp.Evaluate[[]string](`[...document.querySelectorAll("[data-logged] [data-command]")].map(c => c.textContent)`))
	if err != nil || len(found) != 2 || found[0] != command || found[1] != "echo earlier; exit 3" {
		t.Errorf("the search found %q, want the stopped Run and then the earlier one: %v", found, err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)
}
