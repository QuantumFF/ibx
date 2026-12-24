package main_test

import (
	"os/exec"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestACommandKeptHereShowsItsThreadAndReasonWhileItRuns(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	p := routedProject(t)
	s := &senderOnly{ibx: p.ibx, sender: p.sender, checkout: p.checkout}
	const (
		thread  = "T3CODE_THREAD_ID=5e55104a-94c3-4dce-a031-c87b7a1b95e2"
		command = `IBX_LOCAL='needs the phone' pnpm test; while :; do :; done`
	)
	p.sender.Env = append(p.sender.Env, thread)
	p.claudeCodeHook(claudeCodeMessage(t, p.checkout, map[string]any{"command": command}))
	entries := readLog(t, p.sender, p.ibx)
	if len(entries) != 1 || entries[0].Session != "t3code/5e55104a-94c3-4dce-a031-c87b7a1b95e2" {
		t.Fatalf("the log holds %+v, want one entry with the thread as its session", entries)
	}

	kept := exec.Command("bash", "-c", `eval 'IBX_LOCAL='"'"'needs the phone'"'"' pnpm test; while :; do :; done' 2>/dev/null`)
	kept.Dir, kept.Env, kept.SysProcAttr = p.checkout, p.sender.Env, &syscall.SysProcAttr{Setpgid: true}
	if err := kept.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-kept.Process.Pid, syscall.SIGKILL); _ = kept.Wait() })

	want := shownLocal{Command: "pnpm test", Session: "T3 Code thread 5e55104a", Dir: p.checkout, Reason: "needs the phone"}
	waitUntil(t, "ibx status to show the kept command", 30*time.Second, func() bool {
		machines := statusOf(t, s)
		return len(machines) == 1 && slices.Contains(machines[0].Local, want)
	})

	d := startDashboard(t, ctx, p.sender, p.ibx)
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page("/")), chromedp.WaitVisible(chromedp.CSS("[data-local]"))); err != nil {
		t.Fatalf("opening the dashboard: %v", err)
	}
	waitUntil(t, "the page to show the kept command", 30*time.Second, func() bool {
		page, err := chromedp.Run(ctx, chromedp.Evaluate[[]shownMachine](readMachines))
		return err == nil && len(page) == 1 && slices.Contains(page[0].Local, want)
	})
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)
}
