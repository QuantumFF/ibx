package main_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/QuantumFF/ibx/internal/harness"
)

const readAnswer = `(document.querySelector("#content form [role=alert]") ?? document.getElementById("notice"))`

func submit(t *testing.T, ctx context.Context, button string) (string, bool) {
	t.Helper()
	before, err := chromedp.Run(ctx, chromedp.Evaluate[string](readAnswer+`.textContent`))
	if err != nil {
		t.Fatal(err)
	}
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS(button))); err != nil {
		t.Fatalf("pressing %s: %v", button, err)
	}
	var text string
	waitUntil(t, "the page to answer "+button, 30*time.Second, func() bool {
		text, err = chromedp.Run(ctx, chromedp.Evaluate[string](readAnswer+`.textContent`))
		return err == nil && text != "" && text != before
	})
	problem, err := chromedp.Run(ctx, chromedp.Evaluate[bool](readAnswer+`.getAttribute("role") === "alert"`))
	if err != nil {
		t.Fatal(err)
	}
	return text, problem
}

func valueOf(t *testing.T, ctx context.Context, selector string) string {
	t.Helper()
	value, err := chromedp.Run(ctx, chromedp.Value(chromedp.CSS(selector)))
	if err != nil {
		t.Fatalf("reading %s: %v", selector, err)
	}
	return value
}

func pageHolds(t *testing.T, ctx context.Context, text string) bool {
	t.Helper()
	html, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.documentElement.outerHTML`))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(html, text)
}

func TestTheDashboardChangesProjectSettingsSecretsAndPermissions(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	s := newReturnedSetup(t, map[string]string{".gitignore": ".env\n", "code.txt": "code\n"})
	s.sender.UseKeyring(harness.StartKeyring(t))
	write(t, s.checkout, ".env", "TOKEN="+secretValue+"\n")
	on := s.sender.Command(s.ibx, "project", "on")
	on.Dir = s.checkout
	if exit, _, stderr := run(t, on); exit != 0 {
		t.Fatalf("ibx project on exited %d\nstderr %q", exit, stderr)
	}
	s.mustRun(t, "true")

	d := startDashboardInTerminal(t, s.sender, s.ibx)
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page(t, "/projects")), chromedp.WaitVisible(chromedp.CSS("[data-permission]"))); err != nil {
		t.Fatalf("opening the Projects page: %v", err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)
	if err := chromedp.Do(ctx, chromedp.EmulateViewport(1280, 900)); err != nil {
		t.Fatal(err)
	}

	t.Run("settings that ibx can't read are refused and kept on the page", func(t *testing.T) {
		before, _ := content(t, s.checkout, "ibx.toml")
		if err := chromedp.Do(ctx, chromedp.SetValue(chromedp.CSS("textarea[name=settings]"), "wrong = 1\n")); err != nil {
			t.Fatal(err)
		}
		text, problem := submit(t, ctx, "#save-settings-0-0")
		if !problem || !strings.Contains(text, "wrong") {
			t.Errorf("the page said %q, want a problem naming the setting", text)
		}
		if kept := valueOf(t, ctx, "textarea[name=settings]"); kept != "wrong = 1\n" {
			t.Errorf("the editor holds %q after the refusal, want the person's text", kept)
		}
		if invalid, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.querySelector("textarea[name=settings]").getAttribute("aria-invalid")`)); err != nil || invalid != "true" {
			t.Errorf("the refused editor has aria-invalid %q, want true: %v", invalid, err)
		}
		wantContent(t, s.checkout, "ibx.toml", before)
	})

	t.Run("edited settings count as saved by ibx", func(t *testing.T) {
		edited := "[commands.\"sh show.sh\"]\nsecrets = [\"DB_URL\"]\n"
		if err := chromedp.Do(ctx, chromedp.SetValue(chromedp.CSS("textarea[name=settings]"), edited)); err != nil {
			t.Fatal(err)
		}
		if text, problem := submit(t, ctx, "#save-settings-0-0"); problem {
			t.Fatalf("saving the settings failed: %s", text)
		}
		wantContent(t, s.checkout, "ibx.toml", edited)
		status := s.sender.Command(s.ibx, "project", "status")
		status.Dir = s.checkout
		if _, stdout, _ := run(t, status); !strings.Contains(stdout, "saved by ibx on this Sender") {
			t.Errorf("ibx project status printed %q, want the settings saved by ibx", stdout)
		}
		if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.CSS(`[data-secret="DB_URL"]`))); err != nil {
			t.Errorf("the page doesn't list the Project Secret the settings name: %v", err)
		}
	})

	t.Run("a Project Secret is saved and never shown", func(t *testing.T) {
		if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS(`[data-secret="DB_URL"] button`)), chromedp.SendKeys(chromedp.CSS("#secret-value-0"), projectSecret)); err != nil {
			t.Fatal(err)
		}
		if text, problem := submit(t, ctx, "#save-secret-0"); problem {
			t.Fatalf("saving the Project Secret failed: %s", text)
		}
		list := s.sender.Command(s.ibx, "secret", "list")
		list.Dir = s.checkout
		if _, stdout, _ := run(t, list); !strings.Contains(stdout, "DB_URL\tsaved") {
			t.Errorf("ibx secret list printed %q, want DB_URL saved", stdout)
		}
		held, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`[...document.querySelectorAll("input")].some((i) => i.value === "`+projectSecret+`")`))
		if err != nil || held || pageHolds(t, ctx, projectSecret) {
			t.Error("the page holds the Project Secret's value")
		}
		if location, err := chromedp.Run(ctx, chromedp.Evaluate[string](`location.href`)); err != nil || strings.Contains(location, projectSecret) {
			t.Errorf("the address %q holds the Project Secret's value: %v", location, err)
		}
	})

	t.Run("a permission lets the Withheld Files onto the Machine", func(t *testing.T) {
		draft := "returned = [\"draft\"]\n"
		if err := chromedp.Do(ctx, chromedp.SetValue(chromedp.CSS("textarea[name=settings]"), draft)); err != nil {
			t.Fatal(err)
		}
		if text, problem := submit(t, ctx, `[data-permission="`+s.machine.Name+`"] button`); problem {
			t.Fatalf("allowing failed: %s", text)
		}
		if exit, stdout, stderr := s.run(t, "cat .env"); exit != 0 || stdout != "TOKEN="+secretValue+"\n" {
			t.Errorf("exited %d with stdout %q and stderr %q, want the Sender's .env", exit, stdout, stderr)
		}
		if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.CSS(`[data-permission="`+s.machine.Name+`"] [data-allowed="true"]`))); err != nil {
			t.Fatalf("the page never showed the permission: %v", err)
		}
		time.Sleep(3 * time.Second)
		if kept := valueOf(t, ctx, "textarea[name=settings]"); kept != draft {
			t.Errorf("the editor holds %q after live updates, want the typed %q", kept, draft)
		}
	})

	t.Run("withdrawing it deletes the copies", func(t *testing.T) {
		if s.machineHolds(t, machineMirrors, secretValue) == "" {
			t.Fatal("the Machine never got the allowed .env")
		}
		text, problem := submit(t, ctx, `[data-permission="`+s.machine.Name+`"] button`)
		if problem || !strings.Contains(text, ".env") {
			t.Errorf("the page said %q, want the deleted .env named", text)
		}
		if found := s.machineHolds(t, machineMirrors, secretValue); found != "" {
			t.Errorf("the Machine still holds the .env in %s", found)
		}
	})

	t.Run("a Project Secret is deleted", func(t *testing.T) {
		if text, problem := submit(t, ctx, `[data-secret="DB_URL"] button`); problem {
			t.Fatalf("deleting failed: %s", text)
		}
		list := s.sender.Command(s.ibx, "secret", "list")
		list.Dir = s.checkout
		if _, stdout, _ := run(t, list); !strings.Contains(stdout, "DB_URL\tnot saved") {
			t.Errorf("ibx secret list printed %q, want DB_URL not saved", stdout)
		}
	})

	t.Run("typed settings survive a change on disk", func(t *testing.T) {
		draft := "returned = [\"typed\"]\n"
		if err := chromedp.Do(ctx, chromedp.SetValue(chromedp.CSS("textarea[name=settings]"), draft)); err != nil {
			t.Fatal(err)
		}
		trust := func() string {
			text, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS("[data-trust]")))
			if err != nil {
				t.Fatal(err)
			}
			return text
		}
		before := trust()
		write(t, s.checkout, "ibx.toml", "returned = [\"elsewhere\"]\n")
		waitUntil(t, "the page to show the changed settings", 30*time.Second, func() bool { return trust() != before })
		if kept := valueOf(t, ctx, "textarea[name=settings]"); kept != draft {
			t.Errorf("the editor holds %q after the settings changed on disk, want the typed %q", kept, draft)
		}
	})

	t.Run("without a terminal the page names the commands instead", func(t *testing.T) {
		plain := startDashboard(t, s.sender, s.ibx)
		if err := chromedp.Do(ctx, chromedp.Navigate(plain.page(t, "/projects")), chromedp.WaitVisible(chromedp.CSS("[data-permission]"))); err != nil {
			t.Fatalf("opening the Projects page: %v", err)
		}
		waitUntil(t, "the page to name ibx permission allow", 30*time.Second, func() bool { return pageHolds(t, ctx, "ibx permission allow MACHINE") })
		if !pageHolds(t, ctx, "ibx secret set NAME") {
			t.Error("the page doesn't name ibx secret set NAME")
		}
		offered, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`document.querySelector("[data-permission] button") !== null || document.querySelector("input[type=password]") !== null`))
		if err != nil || offered {
			t.Errorf("the page offers an Allow button or the Project Secret form without a terminal: %v", err)
		}
		checkAccessibility(t, ctx, 1280, 900)
		checkAccessibility(t, ctx, 360, 740)
	})

	if files := s.sender.FilesContaining(t, projectSecret); len(files) > 0 {
		t.Errorf("the Project Secret is on the Sender's disk in %q", files)
	}
}
