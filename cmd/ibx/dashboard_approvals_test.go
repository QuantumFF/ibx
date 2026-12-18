package main_test

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
	"github.com/chromedp/chromedp"
)

func startDashboardInTerminal(t *testing.T, sender *harness.Sender, ibx string) string {
	t.Helper()
	cmd := sender.Command(ibx, "dashboard")
	cmd.Env = append(cmd.Env, "DISPLAY=", "WAYLAND_DISPLAY=")
	term := harness.StartInTerminal(t, cmd)
	term.WaitFor(t, "It stops")
	link := regexp.MustCompile(`http://\S+`).FindString(term.Output())
	if link == "" {
		t.Fatalf("ibx dashboard printed no link:\n%s", term.Output())
	}
	return link
}

func approvalsPage(t *testing.T, ctx context.Context, link string) {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	if err := chromedp.Do(ctx, chromedp.Navigate(link), chromedp.Navigate(u.Scheme+"://"+u.Host+"/approvals/"), chromedp.WaitVisible(chromedp.CSS("#waiting-heading"))); err != nil {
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
	s := &senderOnly{ibx: p.ibx, sender: p.sender, checkout: p.checkout}
	d := startDashboard(t, s)

	approvalsPage(t, ctx, d.link)
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.CSS(`[data-approval="`+id+`"]`))); err != nil {
		t.Fatal(err)
	}
	buttons, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.querySelectorAll("[data-approval] button").length`))
	if err != nil || buttons != 0 {
		t.Errorf("the page offers %d buttons to approve with: %v", buttons, err)
	}

	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	resp, err := c.Get(d.link)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	u, _ := url.Parse(d.link)
	root := u.Scheme + "://" + u.Host
	req, _ := http.NewRequest(http.MethodPost, root+"/approvals/"+id, strings.NewReader(url.Values{"answer": {"y"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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
	checkAccessibility(t, ctx, 360, 740)
	if err := chromedp.Do(ctx, chromedp.SendKeys(password, sudoPassword), chromedp.Click(chromedp.CSS("#use-"+m.Name)), chromedp.WaitNotPresent(password)); err != nil {
		t.Fatalf("giving the password on the page: %v", err)
	}
	notice, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS("#notice")))
	if err != nil || !strings.Contains(notice, "Saved") {
		t.Errorf("after the password the page says %q: %v", notice, err)
	}

	if got := p.mustRun(t, p.checkout, "echo the command ran"); got != "the command ran\n" {
		t.Errorf("the Run printed %q after the approval", got)
	}
	if got := m.ExecAsRoot(t, "cat /root/ran-as"); got != "0\n" {
		t.Errorf("the approved sudo command ran as %q, want root", got)
	}
	assertNoPasswordAnywhere(t, p)
}
