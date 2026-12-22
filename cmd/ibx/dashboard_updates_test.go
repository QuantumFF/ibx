package main_test

import (
	"context"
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

func TestTheUpdatesPageInstallsAnUpdateAndGoesBack(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	u := newUpdating(t, "1.0.0")
	u.publish(t, harness.BuildIBX(t, "1.0.1"))
	d := startDashboard(t, u.sender, u.program)

	if err := chromedp.Do(ctx, chromedp.Navigate(d.page(t, "/updates")), chromedp.WaitVisible(chromedp.CSS("#update-now"))); err != nil {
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
	waitForText(t, ctx, "[data-installed]", "1.0.1")
	waitForText(t, ctx, "[data-restart]", "This dashboard still runs 1.0.0. Start ibx dashboard again to use the installed build.")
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
	d := startDashboard(t, u.sender, u.program)
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page(t, "/updates")), chromedp.WaitVisible(chromedp.CSS("[data-refusal]"))); err != nil {
		t.Fatalf("opening the Updates page: %v", err)
	}
	waitForText(t, ctx, "[data-refusal]", "No updates here: this is a development build of ibx, which doesn't update itself.")
	controls, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.querySelectorAll("#content button").length`))
	if err != nil || controls != 0 {
		t.Errorf("the page offers %d controls: %v", controls, err)
	}
	checkAccessibility(t, ctx, 1280, 900)
}
