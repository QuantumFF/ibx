package main_test

import (
	"context"
	"fmt"
	"syscall"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
	"github.com/chromedp/chromedp"
)

func waitForText(t *testing.T, ctx context.Context, selector, want string) {
	t.Helper()
	waitUntil(t, selector+" to say "+want, 30*time.Second, func() bool {
		said, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector("`+selector+`")?.textContent ?? ""`))
		return err == nil && said == want
	})
}

func keepRestarting(t *testing.T, u *updating) string {
	t.Helper()
	port := choosePort(t, u.sender, u.program)
	cmd := u.sender.Command("sh", "-c", `while :; do "$0" service run; sleep 0.2; done`, u.program)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); _ = cmd.Wait() })
	waitForService(t, u.sender, u.program)
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}

func TestTheUpdatesPageInstallsAnUpdateAndGoesBack(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	u := newUpdating(t, "1.0.0")
	u.publish(t, harness.BuildIBX(t, "1.0.1"))
	root := keepRestarting(t, u)
	if err := chromedp.Do(ctx, chromedp.Navigate(newPairingLink(t, u.sender, u.program)), chromedp.WaitVisible(chromedp.ID("live-state"))); err != nil {
		t.Fatalf("pairing the browser: %v", err)
	}

	if err := chromedp.Do(ctx, chromedp.Navigate(root+"/updates"), chromedp.WaitVisible(chromedp.CSS("#update-now"))); err != nil {
		t.Fatalf("opening the Updates page: %v", err)
	}
	waitForText(t, ctx, "[data-installed]", "1.0.0")
	waitForText(t, ctx, "[data-checked-at]", "ibx hasn't looked for a newer build yet.")

	if err := chromedp.Do(ctx, chromedp.Focus(chromedp.ID("automatic-updates")), chromedp.KeyEvent(" ")); err != nil {
		t.Fatal(err)
	}
	waitForNotice(t, ctx, "Automatic updates are on. ibx looks for a newer build every 10 minutes.")
	checkControlContrast(t, ctx, "automatic-updates")
	if got := u.mustIBX(t, "update", "status"); !hasLine(got, "automatic updates on") {
		t.Errorf("after turning them on, ibx update status says:\n%s", got)
	}

	if err := chromedp.Do(ctx, chromedp.Click(chromedp.ID("update-now"))); err != nil {
		t.Fatal(err)
	}
	waitForNotice(t, ctx, "Updated ibx from 1.0.0 to 1.0.1.")
	if err := chromedp.Do(ctx, chromedp.WaitNotPresent(chromedp.CSS(`#live-state[data-connection="on"]`)), chromedp.WaitVisible(chromedp.CSS(`#live-state[data-connection="on"]`)), chromedp.Click(chromedp.ID("alerts")), chromedp.WaitVisible(chromedp.CSS("[data-alert=updated] button"))); err != nil {
		t.Fatalf("waiting for the page to notice the new build: %v", err)
	}
	checkAccessibility(t, ctx, 360, 740)
	if err := chromedp.Do(ctx, chromedp.EmulateViewport(1280, 900), chromedp.Click(chromedp.CSS("[data-alert=updated] button")), chromedp.WaitNotPresent(chromedp.CSS("[data-alert=updated]")), chromedp.WaitVisible(chromedp.ID("roll-back"))); err != nil {
		t.Fatalf("reloading the page: %v", err)
	}
	waitForText(t, ctx, "#roll-back", "Go back to 1.0.0")
	u.wantVersion(t, "1.0.1")
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)

	if err := chromedp.Do(ctx, chromedp.Focus(chromedp.ID("roll-back")), chromedp.KeyEvent("\r")); err != nil {
		t.Fatal(err)
	}
	waitForNotice(t, ctx, "Went back to ibx 1.0.0. Automatic updates skip the build you left and wait for a newer one.")
	waitForText(t, ctx, "[data-skipping]", "Automatic updates skip the build you went back from. Update now installs it again.")
	waitUntil(t, "the button to go back to leave the page", 10*time.Second, func() bool {
		gone, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`document.getElementById("roll-back") === null`))
		return err == nil && gone
	})
	if focused := focusedID(t, ctx); focused != "update-now" {
		t.Errorf("after going back, the focus is on %q, want update-now", focused)
	}
	u.wantVersion(t, "1.0.0")
}

func TestTheUpdatesPageOfADevelopmentBuildOnlySaysWhy(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	u := newUpdating(t, "")
	d := startDashboard(t, ctx, u.sender, u.program)
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page("/updates")), chromedp.WaitVisible(chromedp.CSS("[data-refusal]"))); err != nil {
		t.Fatalf("opening the Updates page: %v", err)
	}
	waitForText(t, ctx, "[data-refusal]", "No updates here: this is a development build of ibx, which doesn't update itself.")
	controls, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.querySelectorAll("#content button").length`))
	if err != nil || controls != 0 {
		t.Errorf("the page offers %d controls: %v", controls, err)
	}
	checkAccessibility(t, ctx, 1280, 900)
}
