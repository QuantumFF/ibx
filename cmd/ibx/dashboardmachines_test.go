package main_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
	"github.com/chromedp/chromedp"
)

func inList(list, name string) bool {
	for line := range strings.Lines(list) {
		if strings.TrimSpace(line) == name {
			return true
		}
	}
	return false
}

func clickAndWait(t *testing.T, ctx context.Context, button string, wait chromedp.CSS) string {
	t.Helper()
	err := chromedp.Do(ctx,
		chromedp.Evaluate[chromedp.Void](`document.body.dataset.before = "yes"`),
		chromedp.Click(chromedp.ID(button)),
		chromedp.WaitNotPresent(chromedp.CSS("body[data-before]")),
		chromedp.WaitVisible(wait),
	)
	if err != nil {
		html, _ := chromedp.Run(context.WithoutCancel(ctx), chromedp.Evaluate[string](`location.href + document.body.outerHTML`))
		t.Fatalf("pressing %s: %v\n%s", button, err, html)
	}
	text, err := chromedp.Run(ctx, chromedp.Text(wait))
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestTheDashboardAddsChangesAndRemovesAMachine(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	m := harness.StartMachines(t, 1)[0]
	s := &senderOnly{ibx: harness.BuildIBX(t, ""), sender: harness.NewSender(t, m)}
	s.sender.NoticeCutsWithin(t, 3*time.Second)
	s.sender.Pause(t, s.ibx)
	d := startDashboard(t, s)
	machines := strings.Replace(d.link, "/?", "/machines?", 1)
	if err := chromedp.Do(ctx, chromedp.Navigate(machines), chromedp.WaitVisible(chromedp.ID("add-name"))); err != nil {
		t.Fatalf("opening the Machines page: %v", err)
	}

	if err := chromedp.Do(ctx, chromedp.SendKeys(chromedp.ID("add-name"), m.Name)); err != nil {
		t.Fatal(err)
	}
	check := clickAndWait(t, ctx, "check-add", "[data-check]")
	for _, want := range []string{"Connected to " + m.Name + " over SSH", "Tools: bash found, rsync found, base64 found", "ibx will install:", "the helper"} {
		if !strings.Contains(check, want) {
			t.Errorf("the check says %q, want it to say %q", check, want)
		}
	}
	if inList(machineList(t, s.ibx, s.sender), m.Name) {
		t.Fatal("the Machine joined the Pool before the person approved")
	}
	checkAccessibility(t, ctx, 1280, 900)
	if added := clickAndWait(t, ctx, "approve-add", "#notice"); !strings.Contains(added, "Added "+m.Name+" to the Pool") {
		t.Errorf("approving said %q", added)
	}
	if !inList(machineList(t, s.ibx, s.sender), m.Name) {
		t.Fatal("ibx machine list doesn't name the approved Machine")
	}

	card := `[data-machine="` + m.Name + `"]`
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.ID("save-"+m.Name))); err != nil {
		t.Fatal(err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)
	changes := map[string]string{
		"run_limit":                 "3",
		"unattended_limit":          "7m0s",
		"only_when_idle":            "true",
		"only_when_plugged_in":      "false",
		"not_while_running":         "steam, cs2",
		"only_when_others_are_full": "always",
		"low_priority":              "while in use",
		"paused":                    "true",
	}
	for name, value := range changes {
		if err := chromedp.Do(ctx, chromedp.SetValue(chromedp.ID("setting-"+m.Name+"-"+name), value)); err != nil {
			t.Fatalf("setting %s: %v", name, err)
		}
	}
	if saved := clickAndWait(t, ctx, "save-"+m.Name, "#notice"); !strings.Contains(saved, "Saved the settings of "+m.Name) {
		t.Errorf("saving said %q", saved)
	}
	settings := func() string {
		exit, out, stderr := run(t, s.sender.Command(s.ibx, "machine", "settings", m.Name))
		if exit != 0 {
			t.Fatalf("ibx machine settings exited %d\nstderr %q", exit, stderr)
		}
		return out
	}
	shown := settings()
	for name, value := range changes {
		if !strings.Contains(shown, name+" "+value+"\n") {
			t.Errorf("after saving %s as %q, ibx machine settings printed\n%s", name, value, shown)
		}
	}

	if resumed := clickAndWait(t, ctx, "resume-"+m.Name, "#notice"); !strings.Contains(resumed, "Resumed") || !strings.Contains(settings(), "paused false\n") {
		t.Errorf("resuming said %q, and ibx machine settings printed\n%s", resumed, settings())
	}
	if paused := clickAndWait(t, ctx, "pause-"+m.Name, "#notice"); !strings.Contains(paused, "Paused") || !strings.Contains(settings(), "paused true\n") {
		t.Errorf("pausing said %q, and ibx machine settings printed\n%s", paused, settings())
	}

	typed := chromedp.ID("setting-" + m.Name + "-not_while_running")
	if err := chromedp.Do(ctx, chromedp.SetValue(typed, ""), chromedp.SendKeys(typed, "blender")); err != nil {
		t.Fatal(err)
	}
	if exit, _, stderr := run(t, s.sender.Command(s.ibx, "machine", "resume", m.Name)); exit != 0 {
		t.Fatalf("ibx machine resume exited %d\nstderr %q", exit, stderr)
	}
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.ID("pause-"+m.Name))); err != nil {
		t.Fatalf("waiting for the page to show the Machine resumed: %v", err)
	}
	if kept, err := chromedp.Run(ctx, chromedp.Value(typed)); err != nil || kept != "blender" {
		t.Errorf("after a live update the field holds %q, want what the person typed: %v", kept, err)
	}
	if paused := clickAndWait(t, ctx, "pause-"+m.Name, "#notice"); !strings.Contains(paused, "Paused") {
		t.Errorf("pausing again said %q", paused)
	}

	m.Cut(t)
	offline := chromedp.CSS(card + " [data-unchangeable]")
	if err := chromedp.Do(ctx, chromedp.WaitVisible(offline)); err != nil {
		t.Fatalf("waiting for the page to show the Machine offline: %v", err)
	}
	if reason, err := chromedp.Run(ctx, chromedp.Text(offline)); err != nil || !strings.Contains(reason, "offline") {
		t.Errorf("the offline Machine's card says %q", reason)
	}
	if n, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.querySelectorAll('`+card+` [name^="setting."], `+card+` [value="pause"]').length`)); err != nil || n != 0 {
		t.Errorf("the offline Machine's card has %d controls that change settings: %v", n, err)
	}
	m.Restore(t)
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.ID("remove-"+m.Name)), chromedp.WaitVisible(chromedp.ID("save-"+m.Name))); err != nil {
		t.Fatalf("waiting for the Machine to come back: %v", err)
	}

	clickAndWait(t, ctx, "remove-"+m.Name, "#confirm-remove")
	if !inList(machineList(t, s.ibx, s.sender), m.Name) {
		t.Fatal("the Machine left the Pool before the person confirmed")
	}
	if removed := clickAndWait(t, ctx, "confirm-remove", "#notice"); !strings.Contains(removed, "Removed "+m.Name) {
		t.Errorf("removing said %q", removed)
	}
	if inList(machineList(t, s.ibx, s.sender), m.Name) {
		t.Error("ibx machine list still names the removed Machine")
	}
}
