package main_test

import (
	"context"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/QuantumFF/ibx/internal/harness"
)

func submit(t *testing.T, ctx context.Context, button string) (string, bool) {
	t.Helper()
	err := chromedp.Do(ctx,
		chromedp.Evaluate[chromedp.Void](`document.getElementById("notice")?.remove()`),
		chromedp.Click(chromedp.CSS(button)),
		chromedp.WaitVisible(chromedp.CSS("#notice")),
	)
	if err != nil {
		t.Fatalf("pressing %s: %v", button, err)
	}
	text, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS("#notice")))
	if err != nil {
		t.Fatal(err)
	}
	problem, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`document.getElementById("notice").getAttribute("role") === "alert"`))
	if err != nil {
		t.Fatal(err)
	}
	return text, problem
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

	d := startDashboard(t, &senderOnly{ibx: s.ibx, sender: s.sender, checkout: s.checkout})
	root := d.link[:strings.Index(d.link, "/?")]
	if err := chromedp.Do(ctx, chromedp.Navigate(d.link), chromedp.Navigate(root+"/projects/"), chromedp.WaitVisible(chromedp.CSS("[data-permission]"))); err != nil {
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
		text, problem := submit(t, ctx, "form[action='/projects/settings'] button")
		if !problem || !strings.Contains(text, "wrong") {
			t.Errorf("the page said %q, want a problem naming the setting", text)
		}
		if kept, err := chromedp.Run(ctx, chromedp.Value(chromedp.CSS("textarea[name=settings]"))); err != nil || kept != "wrong = 1\n" {
			t.Errorf("the editor holds %q after the refusal, want the person's text: %v", kept, err)
		}
		wantContent(t, s.checkout, "ibx.toml", before)
	})

	t.Run("edited settings count as saved by ibx", func(t *testing.T) {
		edited := "[commands.\"sh show.sh\"]\nsecrets = [\"DB_URL\"]\n"
		if err := chromedp.Do(ctx, chromedp.SetValue(chromedp.CSS("textarea[name=settings]"), edited)); err != nil {
			t.Fatal(err)
		}
		if text, problem := submit(t, ctx, "form[action='/projects/settings'] button"); problem {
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
		if err := chromedp.Do(ctx, chromedp.SetValue(chromedp.CSS("#secret-name-0"), "DB_URL"), chromedp.SetValue(chromedp.CSS("#secret-value-0"), projectSecret)); err != nil {
			t.Fatal(err)
		}
		if text, problem := submit(t, ctx, "form[action='/projects/secrets/set'] button"); problem {
			t.Fatalf("saving the Project Secret failed: %s", text)
		}
		list := s.sender.Command(s.ibx, "secret", "list")
		list.Dir = s.checkout
		if _, stdout, _ := run(t, list); !strings.Contains(stdout, "DB_URL\tsaved") {
			t.Errorf("ibx secret list printed %q, want DB_URL saved", stdout)
		}
		if pageHolds(t, ctx, projectSecret) {
			t.Error("the page holds the Project Secret's value")
		}
	})

	t.Run("a permission lets the Withheld Files onto the Machine", func(t *testing.T) {
		if text, problem := submit(t, ctx, `[data-permission="`+s.machine.Name+`"] button`); problem {
			t.Fatalf("allowing failed: %s", text)
		}
		if exit, stdout, stderr := s.run(t, "cat .env"); exit != 0 || stdout != "TOKEN="+secretValue+"\n" {
			t.Errorf("exited %d with stdout %q and stderr %q, want the Sender's .env", exit, stdout, stderr)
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

	if files := s.sender.FilesContaining(t, projectSecret); len(files) > 0 {
		t.Errorf("the Project Secret is on the Sender's disk in %q", files)
	}
}
