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

func choose(t *testing.T, ctx context.Context, id, value string) {
	t.Helper()
	err := chromedp.Do(ctx,
		chromedp.Click(chromedp.ID(id)),
		chromedp.Click(chromedp.CSS(`[data-slot="select-content"][data-open] [data-choice="`+value+`"]`)),
		chromedp.WaitNotPresent(chromedp.CSS(`[data-slot="select-content"][data-open]`)),
	)
	if err != nil {
		t.Fatalf("choosing %q for %s: %v", value, id, err)
	}
}

func press(t *testing.T, ctx context.Context, id, want string) {
	t.Helper()
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.ID(id))); err != nil {
		t.Fatalf("pressing %s: %v", id, err)
	}
	waitForNotice(t, ctx, want)
}

func TestTheDashboardAddsChangesAndRemovesAMachine(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	m := harness.StartMachines(t, 1)[0]
	s := &senderOnly{ibx: harness.BuildIBX(t, ""), sender: harness.NewSender(t, m)}
	s.sender.NoticeCutsWithin(t, 3*time.Second)
	s.sender.Pause(t, s.ibx)
	d := startDashboardInTerminal(t, s.sender, s.ibx)
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page(t, "/machines/manage")), chromedp.WaitVisible(chromedp.ID("add-name"))); err != nil {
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
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page(t, "/machines")), chromedp.WaitVisible(chromedp.ID("save-"+m.Name))); err != nil {
		t.Fatalf("opening the Machines page: %v", err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)
	typedSettings := map[string]string{
		"run_limit":         "3",
		"unattended_limit":  "7m0s",
		"not_while_running": "steam, cs2",
	}
	chosenSettings := map[string]string{
		"only_when_idle":            "true",
		"only_when_plugged_in":      "false",
		"only_when_others_are_full": "always",
		"low_priority":              "while in use",
		"paused":                    "true",
	}
	for name, value := range typedSettings {
		if err := chromedp.Do(ctx, chromedp.SetValue(chromedp.ID("setting-"+m.Name+"-"+name), value)); err != nil {
			t.Fatalf("setting %s: %v", name, err)
		}
	}
	for name, value := range chosenSettings {
		choose(t, ctx, "setting-"+m.Name+"-"+name, value)
	}
	press(t, ctx, "save-"+m.Name, "Saved the settings of "+m.Name+".")
	settings := func() string {
		exit, out, stderr := run(t, s.sender.Command(s.ibx, "machine", "settings", m.Name))
		if exit != 0 {
			t.Fatalf("ibx machine settings exited %d\nstderr %q", exit, stderr)
		}
		return out
	}
	shown := settings()
	for _, changes := range []map[string]string{typedSettings, chosenSettings} {
		for name, value := range changes {
			if !strings.Contains(shown, name+" "+value+"\n") {
				t.Errorf("after saving %s as %q, ibx machine settings printed\n%s", name, value, shown)
			}
		}
	}

	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.ID("resume-"+m.Name))); err != nil {
		t.Fatalf("waiting for the page to show the Machine Paused: %v", err)
	}
	press(t, ctx, "resume-"+m.Name, "Resumed "+m.Name+".")
	if !strings.Contains(settings(), "paused false\n") {
		t.Errorf("after resuming, ibx machine settings printed\n%s", settings())
	}
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.ID("pause-"+m.Name))); err != nil {
		t.Fatalf("waiting for the page to show the Machine resumed: %v", err)
	}
	press(t, ctx, "pause-"+m.Name, "Paused "+m.Name+".")
	if !strings.Contains(settings(), "paused true\n") {
		t.Errorf("after pausing, ibx machine settings printed\n%s", settings())
	}
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.ID("resume-"+m.Name))); err != nil {
		t.Fatalf("waiting for the page to show the Machine Paused: %v", err)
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
	press(t, ctx, "save-"+m.Name, "Saved the settings of "+m.Name+".")
	shown = settings()
	if !strings.Contains(shown, "not_while_running blender\n") || !strings.Contains(shown, "paused false\n") {
		t.Errorf("saving after ibx machine resume should send only not_while_running, but ibx machine settings printed\n%s", shown)
	}

	m.Cut(t)
	offline := chromedp.CSS(card + " [data-unchangeable]")
	if err := chromedp.Do(ctx, chromedp.WaitVisible(offline)); err != nil {
		t.Fatalf("waiting for the page to show the Machine offline: %v", err)
	}
	if reason, err := chromedp.Run(ctx, chromedp.Text(offline)); err != nil || !strings.Contains(reason, "offline") {
		t.Errorf("the offline Machine's card says %q", reason)
	}
	if n, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.querySelectorAll('`+card+` [id^="setting-"], `+card+` [id^="pause-"], `+card+` [id^="save-"]').length`)); err != nil || n != 0 {
		t.Errorf("the offline Machine's card has %d controls that change settings: %v", n, err)
	}
	m.Restore(t)
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.ID("save-"+m.Name))); err != nil {
		t.Fatalf("waiting for the Machine to come back: %v", err)
	}

	if err := chromedp.Do(ctx, chromedp.Click(chromedp.ID("manage-machines")), chromedp.WaitVisible(chromedp.ID("remove-"+m.Name))); err != nil {
		t.Fatalf("following the link to remove Machines: %v", err)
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
