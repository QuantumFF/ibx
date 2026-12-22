package main_test

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
	"github.com/chromedp/chromedp"
)

func approvalsPage(t *testing.T, ctx context.Context, d *dashboardProcess) {
	t.Helper()
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page(t, "/approvals")), chromedp.WaitVisible(chromedp.CSS("#waiting-heading"))); err != nil {
		t.Fatalf("opening the Approvals page: %v", err)
	}
}

func TestTheDashboardApprovesSettingsThatWaitInAnyProject(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	p := newProject(t)
	content := "os = \"linux\"\n"
	p.write(filepath.Join(p.checkout, "ibx.toml"), content)
	id := p.waitingSettings()
	if id == "" {
		t.Fatal("the settings don't wait for approval")
	}

	approvalsPage(t, ctx, startDashboardInTerminal(t, p.sender, p.ibx))
	card := `[data-approval="` + id + `"]`
	shown, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS(card+" [data-detail]")))
	if err != nil {
		t.Fatalf("the page doesn't show %s: %v", id, err)
	}
	if shown != strings.TrimRight(content, "\n") && shown != content {
		t.Errorf("the page shows %q to approve, want the file's exact text %q", shown, content)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)

	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS("#approve-"+id+"-y")), chromedp.WaitNotPresent(chromedp.CSS(card))); err != nil {
		t.Fatalf("approving on the page: %v", err)
	}
	if notice := approvalNotice(t, ctx); notice != "Approved the Project settings." {
		t.Errorf("after approving the page says %q", notice)
	}
	if got := p.mustIBX(p.checkout, "approvals"); got != "Nothing waits for approval.\n" {
		t.Errorf("after approving on the page, ibx approvals says %q", got)
	}
	if got := p.mustIBX(p.checkout, "project", "status"); !strings.Contains(got, "was approved on this Sender") {
		t.Errorf("after approving on the page, ibx project status says:\n%s", got)
	}
}

func TestADashboardAnAgentStartedOnlyListsApprovals(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	p := newProject(t)
	p.write(filepath.Join(p.checkout, "ibx.toml"), "os = \"linux\"\n")
	id := p.waitingSettings()
	d := startDashboard(t, p.sender, p.ibx)

	approvalsPage(t, ctx, d)
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.CSS(`[data-approval="`+id+`"]`))); err != nil {
		t.Fatal(err)
	}
	buttons, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.querySelectorAll("#content button, #content input").length`))
	if err != nil || buttons != 0 {
		t.Errorf("the page offers %d controls to approve with: %v", buttons, err)
	}
	text, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS("#content")))
	if err != nil || !strings.Contains(text, "started without an interactive terminal") || !strings.Contains(text, "ibx approve "+id) {
		t.Errorf("the page says %q, want how to approve in a terminal: %v", text, err)
	}

	alert := chromedp.CSS(`[data-alert] a[href="/approvals"]`)
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.ID("alerts")), chromedp.WaitVisible(alert)); err != nil {
		t.Fatalf("opening the alerts: %v", err)
	}
	if said, err := chromedp.Run(ctx, chromedp.Text(alert)); err != nil || !strings.Contains(said, "1 approval waits for you") {
		t.Errorf("the alert says %q, want the waiting approval: %v", said, err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)

	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	resp, err := c.Get(d.link)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	u, _ := url.Parse(d.link)
	root := u.Scheme + "://" + u.Host
	req, _ := http.NewRequest(http.MethodPost, root+"/api/approvals/approve", strings.NewReader(`{"id":"`+id+`","answer":"y"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", root)
	resp, err = c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("approving through a dashboard started without a terminal answered %d, want %d", resp.StatusCode, http.StatusForbidden)
	}
	if p.waitingSettings() != id {
		t.Error("the settings no longer wait")
	}
}

func TestTheDashboardApprovesASudoCommandAndKeepsThePassword(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	p := newSetupPool(t, 1, map[string]string{"deps.lock": "one\n"})
	m := p.machines[0]
	m.RequireSudoPassword(t, sudoPassword)
	p.sender.UseKeyring(harness.StartKeyring(t))
	p.save(t, p.checkout, sudoScript)
	if exit, _, _ := p.ibxIn(t, p.checkout, "", "run", "true"); exit != ibxFailure {
		t.Fatalf("ibx run exited %d before the approval, want %d", exit, ibxFailure)
	}
	id := p.waitingSudo(t)

	approvalsPage(t, ctx, startDashboardInTerminal(t, p.sender, p.ibx))
	card := `[data-approval="` + id + `"]`
	shown, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS(card+" [data-detail]")))
	if err != nil || strings.TrimSpace(shown) != sudoCommand {
		t.Fatalf("the page shows %q to approve, want %q: %v", shown, sudoCommand, err)
	}
	password := chromedp.CSS("#password-" + m.Name)
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS("#approve-"+id+"-y")), chromedp.WaitVisible(password)); err != nil {
		t.Fatalf("approving on the page: %v", err)
	}
	intro, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS("[data-password]")))
	if err != nil || !strings.Contains(intro, "any program running as you can read it") {
		t.Errorf("the password form says %q, want the risk of saving it: %v", intro, err)
	}
	saving, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector("#save-`+m.Name+`").getAttribute("aria-checked")`))
	if err != nil || saving != "true" {
		t.Errorf("Save it in my keyring is checked %q, want it checked at first: %v", saving, err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)

	if err := chromedp.Do(ctx, chromedp.SendKeys(password, "not-the-password"), chromedp.Click(chromedp.CSS("#use-"+m.Name)), chromedp.WaitVisible(chromedp.CSS(`[data-password] [role="alert"]`))); err != nil {
		t.Fatalf("giving a wrong password on the page: %v", err)
	}
	if refused, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS(`[data-password] [role="alert"]`))); err != nil || !strings.Contains(refused, "didn't work") {
		t.Errorf("after a wrong password the page says %q: %v", refused, err)
	}
	if err := chromedp.Do(ctx, chromedp.WaitVisible(password)); err != nil {
		t.Fatalf("after a wrong password the page doesn't ask again: %v", err)
	}

	if err := chromedp.Do(ctx, chromedp.SetValue(password, ""), chromedp.SendKeys(password, sudoPassword)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	typed, err := chromedp.Run(ctx, chromedp.Value(password))
	if err != nil || typed != sudoPassword {
		t.Errorf("after live updates the password field holds %d characters, want what was typed: %v", len(typed), err)
	}
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS("#use-"+m.Name)), chromedp.WaitNotPresent(password)); err != nil {
		t.Fatalf("giving the password on the page: %v", err)
	}
	if notice := approvalNotice(t, ctx); !strings.Contains(notice, "Saved") {
		t.Errorf("after the password the page says %q", notice)
	}
	location, err := chromedp.Run(ctx, chromedp.Evaluate[string](`location.href`))
	if err != nil || strings.Contains(location, sudoPassword) {
		t.Errorf("the password is in the page's address: %v", err)
	}

	if got := p.mustRun(t, p.checkout, "echo the command ran"); got != "the command ran\n" {
		t.Errorf("the Run printed %q after the approval", got)
	}
	if got := m.ExecAsRoot(t, "cat /root/ran-as"); got != "0\n" {
		t.Errorf("the approved sudo command ran as %q, want root", got)
	}
	assertNoPasswordAnywhere(t, p)
}

func approvalNotice(t *testing.T, ctx context.Context) string {
	t.Helper()
	notice, err := chromedp.Run(ctx, chromedp.Poll[string](`document.querySelector("#notice")?.textContent || false`))
	if err != nil {
		t.Fatalf("the status line stays empty: %v", err)
	}
	return notice
}
