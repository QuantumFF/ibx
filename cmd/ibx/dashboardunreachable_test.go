package main_test

import (
	"context"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
	"github.com/chromedp/chromedp"
)

const pageWithoutAMachineWithin = 6 * time.Second

func waitForPage(t *testing.T, ctx context.Context, what, shown string) {
	t.Helper()
	waitUntil(t, what, pageWithoutAMachineWithin, func() bool {
		there, err := chromedp.Run(ctx, chromedp.Evaluate[bool](shown))
		return err == nil && there
	})
}

func shownAs(machine, badge string) string {
	return `document.querySelector('[data-machine="` + machine + `"] [data-state]')?.textContent === "` + badge + `"`
}

func TestTheDashboardWorksWhileAMachineIsUnreachable(t *testing.T) {
	t.Parallel()
	for name, connected := range map[string]bool{
		"when the page opens":             false,
		"after its connection was in use": true,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := openBrowser(t)
			m := harness.StartMachines(t, 1)[0]
			s := &senderOnly{ibx: harness.BuildIBX(t, ""), sender: harness.NewSender(t, m)}
			s.sender.AddMachine(t, s.ibx, m)
			if !connected {
				m.Cut(t)
			}
			d := startDashboard(t, ctx, s.sender, s.ibx)
			if connected {
				if err := chromedp.Do(ctx, chromedp.Navigate(d.page("/"))); err != nil {
					t.Fatal(err)
				}
				waitForPage(t, ctx, "the Pool page to show the Machine", shownAs(m.Name, "Taking Runs"))
				m.Cut(t)
				waitUntil(t, "the open page to say the Machine is unavailable", 15*time.Second, func() bool {
					there, err := chromedp.Run(ctx, chromedp.Evaluate[bool](shownAs(m.Name, "Unavailable")))
					return err == nil && there
				})
			}
			for path, shown := range map[string]string{
				"/":         shownAs(s.sender.Name, "Paused") + " && " + shownAs(m.Name, "Unavailable"),
				"/queue":    `document.querySelector('section[aria-label="Queue"]') !== null`,
				"/machines": `document.getElementById("choose-` + s.sender.Name + `") !== null`,
			} {
				if err := chromedp.Do(ctx, chromedp.Navigate(d.page(path))); err != nil {
					t.Fatal(err)
				}
				started := time.Now()
				waitForPage(t, ctx, "the page "+path+" to show what the other Machine reports", shown)
				t.Logf("%s took %s", path, time.Since(started))
			}
			m.Restore(t)
			if err := chromedp.Do(ctx, chromedp.Navigate(d.page("/"))); err != nil {
				t.Fatal(err)
			}
			waitUntil(t, "the Machine to come back", 60*time.Second, func() bool {
				there, err := chromedp.Run(ctx, chromedp.Evaluate[bool](shownAs(m.Name, "Taking Runs")))
				return err == nil && there
			})
		})
	}
}
