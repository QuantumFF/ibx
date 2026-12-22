package main_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func inList(list, name string) bool {
	for line := range strings.Lines(list) {
		if strings.TrimSpace(line) == name {
			return true
		}
	}
	return false
}

func pressUntilNotice(t *testing.T, ctx context.Context, id, part string) string {
	t.Helper()
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.ID(id))); err != nil {
		t.Fatalf("pressing %s: %v", id, err)
	}
	var said string
	waitUntil(t, "the status line to say "+part, 60*time.Second, func() bool {
		said, _ = chromedp.Run(ctx, chromedp.Evaluate[string](`document.getElementById("notice").textContent`))
		return strings.Contains(said, part)
	})
	return said
}

func checkFromPage(t *testing.T, ctx context.Context, name string) string {
	t.Helper()
	err := chromedp.Do(ctx,
		chromedp.SendKeys(chromedp.ID("add-name"), name),
		chromedp.Click(chromedp.ID("check-add")),
		chromedp.WaitVisible(chromedp.CSS("[data-check]")),
	)
	if err != nil {
		t.Fatalf("checking %s: %v", name, err)
	}
	check, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS("[data-check]")))
	if err != nil {
		t.Fatal(err)
	}
	return check
}

func choose(t *testing.T, ctx context.Context, id, value string) {
	t.Helper()
	toggle := value == "true" || value == "false"
	if toggle {
		if on, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.getElementById("`+id+`").getAttribute("aria-checked")`)); err != nil || on == value {
			if err != nil {
				t.Fatalf("reading %s: %v", id, err)
			}
			return
		}
	} else {
		id += "-" + strings.ReplaceAll(value, " ", "-")
		value = "true"
	}
	if err := chromedp.Do(ctx, chromedp.Evaluate[chromedp.Void](`document.getElementById("`+id+`").scrollIntoView({block: "center"})`), chromedp.Click(chromedp.ID(id)), chromedp.WaitVisible(chromedp.CSS(`[id="`+id+`"][aria-checked="`+value+`"]`))); err != nil {
		t.Fatalf("choosing %s: %v", id, err)
	}
}

func press(t *testing.T, ctx context.Context, id, want string) {
	t.Helper()
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.ID(id))); err != nil {
		t.Fatalf("pressing %s: %v", id, err)
	}
	waitForNotice(t, ctx, want)
}

const holdSavingScript = `((stage) => {
	const send = window.fetch
	const held = new Promise((release) => { window.releaseSaving = release })
	window.savingAnswered = false
	window.fetch = async (path, init) => {
		if (path !== "/api/machines/settings" || init?.method !== "POST") {
			return send(path, init)
		}
		window.fetch = send
		if (stage === "request") {
			await held
		}
		const answer = await send(path, init)
		window.savingAnswered = true
		await held
		return answer
	}
	return true
})`

func holdSaving(t *testing.T, ctx context.Context, stage string) {
	t.Helper()
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](holdSavingScript+`("`+stage+`")`)); err != nil {
		t.Fatalf("holding the next save's %s: %v", stage, err)
	}
}

const saving = `form[data-saving="true"]`

func releaseSaving(t *testing.T, ctx context.Context) {
	t.Helper()
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(window.releaseSaving(), true)`)); err != nil {
		t.Fatal(err)
	}
	if err := chromedp.Do(ctx, chromedp.WaitNotPresent(chromedp.CSS(saving))); err != nil {
		t.Fatalf("waiting for the save to answer: %v", err)
	}
}

const typeAndSaveOnAnswer = `((field, save, value) => {
	const input = document.getElementById(field)
	const button = document.getElementById(save)
	window.savedAgain = false
	const type = () => {
		if (input.readOnly || button.form.dataset.saving === "true") {
			return setTimeout(type, 0)
		}
		Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(input, value)
		input.dispatchEvent(new Event("input", { bubbles: true }))
		setTimeout(() => {
			button.click()
			window.savedAgain = true
		}, 0)
	}
	type()
	return true
})`

func TestTheDashboardAddsChangesAndRemovesAMachine(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	m := harness.StartMachines(t, 1)[0]
	s := &senderOnly{ibx: harness.BuildIBX(t, ""), sender: harness.NewSender(t, m)}
	s.sender.NoticeCutsWithin(t, 3*time.Second)
	s.sender.Pause(t, s.ibx)
	d := startDashboardInTerminal(t, s.sender, s.ibx)
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page(t, "/machines?add=true")), chromedp.WaitVisible(chromedp.ID("add-name"))); err != nil {
		t.Fatalf("opening the Machines page: %v", err)
	}

	check := checkFromPage(t, ctx, m.Name)
	for _, want := range []string{"Connected to " + m.Name + " over SSH", "Tools: bash found, rsync found, base64 found", "ibx will install:", "the helper"} {
		if !strings.Contains(check, want) {
			t.Errorf("the check says %q, want it to say %q", check, want)
		}
	}
	if inList(machineList(t, s.ibx, s.sender), m.Name) {
		t.Fatal("the Machine joined the Pool before the person approved")
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)
	checkControlContrast(t, ctx, "add-name")
	if added := pressUntilNotice(t, ctx, "approve-add", "Added "+m.Name+" to the Pool"); !strings.Contains(added, "printed: ibx ") {
		t.Errorf("approving said %q, want the test command's output", added)
	}
	if !inList(machineList(t, s.ibx, s.sender), m.Name) {
		t.Fatal("ibx machine list doesn't name the approved Machine")
	}

	card := `[data-machine="` + m.Name + `"]`
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.ID("save-"+m.Name))); err != nil {
		t.Fatalf("waiting for the added Machine's settings: %v", err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)
	typedSettings := map[string]string{
		"run_limit":         "3",
		"unattended_limit":  "7",
		"not_while_running": "steam, cs2",
	}
	chosenSettings := map[string]string{
		"only_when_idle":            "true",
		"only_when_plugged_in":      "false",
		"only_when_others_are_full": "always",
		"low_priority":              "while in use",
	}
	for name, value := range typedSettings {
		field := chromedp.ID("setting-" + m.Name + "-" + name)
		if err := chromedp.Do(ctx, chromedp.SetValue(field, ""), chromedp.SendKeys(field, value)); err != nil {
			t.Fatalf("setting %s: %v", name, err)
		}
	}
	for name, value := range chosenSettings {
		choose(t, ctx, "setting-"+m.Name+"-"+name, value)
	}
	press(t, ctx, "save-"+m.Name, "Saved the settings of "+m.Name+".")
	for name, value := range typedSettings {
		if shown, err := chromedp.Run(ctx, chromedp.Value(chromedp.ID("setting-"+m.Name+"-"+name))); err != nil || shown != value {
			t.Errorf("right after saving %s as %q the field shows %q, want the saved value before the next live update: %v", name, value, shown, err)
		}
	}
	settings := func() string {
		exit, out, stderr := run(t, s.sender.Command(s.ibx, "machine", "settings", m.Name))
		if exit != 0 {
			t.Fatalf("ibx machine settings exited %d\nstderr %q", exit, stderr)
		}
		return out
	}
	shown := settings()
	typedSettings["unattended_limit"] = "7m0s"
	for _, changes := range []map[string]string{typedSettings, chosenSettings} {
		for name, value := range changes {
			if !strings.Contains(shown, name+" "+value+"\n") {
				t.Errorf("after saving %s as %q, ibx machine settings printed\n%s", name, value, shown)
			}
		}
	}

	press(t, ctx, "pause-"+m.Name, "Paused "+m.Name+".")
	if !strings.Contains(settings(), "paused true\n") {
		t.Errorf("after pausing, ibx machine settings printed\n%s", settings())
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
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.ID("resume-"+m.Name))); err != nil {
		t.Fatalf("waiting for the page to show the Machine Paused again: %v", err)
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

	if exit, _, stderr := run(t, s.sender.Command(s.ibx, "machine", "set", m.Name, "run_limit", "5")); exit != 0 {
		t.Fatalf("ibx machine set exited %d\nstderr %q", exit, stderr)
	}
	limit := chromedp.ID("setting-" + m.Name + "-run_limit")
	waitUntil(t, "the page to show the run_limit set by ibx machine set", 10*time.Second, func() bool {
		value, err := chromedp.Run(ctx, chromedp.Value(limit))
		return err == nil && value == "5"
	})
	saveAgain := func(want string) string {
		press(t, ctx, "save-"+m.Name, "Saved the settings of "+m.Name+".")
		var shown string
		waitUntil(t, "ibx machine settings to print "+want, 10*time.Second, func() bool {
			shown = settings()
			return strings.Contains(shown, want+"\n")
		})
		return shown
	}
	if err := chromedp.Do(ctx, chromedp.SetValue(typed, ""), chromedp.SendKeys(typed, "steam")); err != nil {
		t.Fatal(err)
	}
	if shown := saveAgain("not_while_running steam"); !strings.Contains(shown, "run_limit 5\n") {
		t.Errorf("saving after ibx machine set should send only not_while_running, but ibx machine settings printed\n%s", shown)
	}

	save := "save-" + m.Name
	limitID := "setting-" + m.Name + "-run_limit"
	if err := chromedp.Do(ctx, chromedp.SetValue(limit, ""), chromedp.SendKeys(limit, "6")); err != nil {
		t.Fatal(err)
	}
	holdSaving(t, ctx, "request")
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.ID(save)), chromedp.WaitVisible(chromedp.CSS(saving))); err != nil {
		t.Fatalf("starting a save: %v", err)
	}
	changeable, err := chromedp.Run(ctx, chromedp.Evaluate[[]string](`[...document.querySelectorAll('`+card+` [id^="setting-"]')].filter((f) => f.tagName === "INPUT" ? !f.readOnly : !f.hasAttribute("data-readonly")).map((f) => f.id)`))
	if err != nil || len(changeable) != 0 {
		t.Errorf("while a save is going, the fields %v can still be changed: %v", changeable, err)
	}
	if err := chromedp.Do(ctx, chromedp.Focus(limit), chromedp.SendKeys(limit, "9")); err != nil {
		t.Fatal(err)
	}
	if focused := focusedID(t, ctx); focused != limitID {
		t.Errorf("while a save is going, the focus is on %q, want the read-only run_limit field to take it", focused)
	}
	if kept, err := chromedp.Run(ctx, chromedp.Value(limit)); err != nil || kept != "6" {
		t.Errorf("typing into run_limit while a save is going changed it to %q, want 6 kept: %v", kept, err)
	}

	if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](typeAndSaveOnAnswer+`("`+limitID+`", "`+save+`", "5")`)); err != nil {
		t.Fatal(err)
	}
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(window.releaseSaving(), true)`)); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the second save to start", 30*time.Second, func() bool {
		again, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`window.savedAgain`))
		return err == nil && again
	})
	if err := chromedp.Do(ctx, chromedp.WaitNotPresent(chromedp.CSS(saving))); err != nil {
		t.Fatalf("waiting for the second save to answer: %v", err)
	}
	if said, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.getElementById("notice").textContent`)); err != nil || said != "Saved the settings of "+m.Name+"." {
		t.Errorf("saving run_limit 5 right after saving 6 said %q, want it saved: %v", said, err)
	}
	if shown := settings(); !strings.Contains(shown, "run_limit 5\n") {
		t.Errorf("after saving run_limit 6 and then 5 before the stream reported 6, ibx machine settings printed\n%s", shown)
	}

	if err := chromedp.Do(ctx, chromedp.SetValue(limit, ""), chromedp.SendKeys(limit, "6")); err != nil {
		t.Fatal(err)
	}
	holdSaving(t, ctx, "answer")
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.ID(save))); err != nil {
		t.Fatalf("starting a save: %v", err)
	}
	waitUntil(t, "the save to reach the helper", 30*time.Second, func() bool {
		answered, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`window.savingAnswered`))
		return err == nil && answered
	})
	for _, args := range [][]string{{"set", m.Name, "run_limit", "7"}, {"pause", m.Name}} {
		if exit, _, stderr := run(t, s.sender.Command(s.ibx, append([]string{"machine"}, args...)...)); exit != 0 {
			t.Fatalf("ibx machine %v exited %d\nstderr %q", args, exit, stderr)
		}
	}
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.ID("resume-"+m.Name))); err != nil {
		t.Fatalf("waiting for the stream to report run_limit 7 and the Pause: %v", err)
	}
	releaseSaving(t, ctx)
	if shown, err := chromedp.Run(ctx, chromedp.Value(limit)); err != nil || shown != "7" {
		t.Errorf("after ibx machine set run_limit 7 during a save of 6, the field shows %q, want the newer 7: %v", shown, err)
	}
	if shown := settings(); !strings.Contains(shown, "run_limit 7\n") {
		t.Errorf("after ibx machine set run_limit 7 during a save of 6, ibx machine settings printed\n%s", shown)
	}
	if exit, _, stderr := run(t, s.sender.Command(s.ibx, "machine", "resume", m.Name)); exit != 0 {
		t.Fatalf("ibx machine resume exited %d\nstderr %q", exit, stderr)
	}
	if err := chromedp.Do(ctx, chromedp.WaitVisible(chromedp.ID("pause-"+m.Name))); err != nil {
		t.Fatalf("waiting for the page to show the Machine resumed: %v", err)
	}

	unattended := chromedp.ID("setting-" + m.Name + "-unattended_limit")
	if err := chromedp.Do(ctx, chromedp.SetValue(unattended, ""), chromedp.SendKeys(unattended, "10")); err != nil {
		t.Fatal(err)
	}
	saveAgain("unattended_limit 10m0s")
	if exit, _, stderr := run(t, s.sender.Command(s.ibx, "machine", "set", m.Name, "unattended_limit", "20m")); exit != 0 {
		t.Fatalf("ibx machine set exited %d\nstderr %q", exit, stderr)
	}
	waitUntil(t, "the page to show the unattended_limit set by ibx machine set", 10*time.Second, func() bool {
		value, err := chromedp.Run(ctx, chromedp.Value(unattended))
		return err == nil && value == "20"
	})
	if err := chromedp.Do(ctx, chromedp.SetValue(typed, ""), chromedp.SendKeys(typed, "cs2")); err != nil {
		t.Fatal(err)
	}
	if shown := saveAgain("not_while_running cs2"); !strings.Contains(shown, "unattended_limit 20m0s\n") {
		t.Errorf("a saved edit the helper stored normalised should not be sent again, but ibx machine settings printed\n%s", shown)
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

	confirm := chromedp.ID("confirm-remove")
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.ID("remove-"+m.Name)), chromedp.WaitVisible(confirm)); err != nil {
		t.Fatalf("asking to remove the Machine: %v", err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	if err := chromedp.Do(ctx, chromedp.KeyEvent(kb.Escape), chromedp.WaitNotPresent(confirm)); err != nil {
		t.Fatalf("closing the question with Escape: %v", err)
	}
	if focused := focusedID(t, ctx); focused != "remove-"+m.Name {
		t.Errorf("after Escape the focus is on %q, want the Remove button", focused)
	}
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.ID("remove-"+m.Name)), chromedp.WaitVisible(confirm)); err != nil {
		t.Fatalf("asking to remove the Machine again: %v", err)
	}
	if !inList(machineList(t, s.ibx, s.sender), m.Name) {
		t.Fatal("the Machine left the Pool before the person confirmed")
	}
	pressUntilNotice(t, ctx, "confirm-remove", "Removed "+m.Name+" with its Mirrors and helper.")
	if focused := focusedID(t, ctx); focused != "notice" {
		t.Errorf("after removing, the focus is on %q, want the status line", focused)
	}
	if inList(machineList(t, s.ibx, s.sender), m.Name) {
		t.Error("ibx machine list still names the removed Machine")
	}
	if err := chromedp.Do(ctx, chromedp.WaitNotPresent(chromedp.CSS(card))); err != nil {
		t.Errorf("waiting for the removed Machine's card to go: %v", err)
	}

	if err := chromedp.Do(ctx,
		chromedp.Click(chromedp.CSS(`nav a[href="/"]`)),
		chromedp.WaitVisible(chromedp.ID("machines")),
		chromedp.Click(chromedp.CSS(`nav a[href="/machines"]`)),
		chromedp.WaitVisible(chromedp.ID("add-machine")),
	); err != nil {
		t.Fatalf("leaving the Machines page and coming back: %v", err)
	}
	if said, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.getElementById("notice").textContent`)); err != nil || said != "" {
		t.Errorf("back on the Machines page the status line says %q, want it cleared when the page changed: %v", said, err)
	}
}

func TestADashboardWithoutATerminalChecksAMachineButDoesntAddIt(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	m := harness.StartMachines(t, 1)[0]
	s := &senderOnly{ibx: harness.BuildIBX(t, ""), sender: harness.NewSender(t, m)}
	d := startDashboard(t, s.sender, s.ibx)
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page(t, "/machines?add=true")), chromedp.WaitVisible(chromedp.ID("add-name"))); err != nil {
		t.Fatalf("opening the Machines page: %v", err)
	}
	if check := checkFromPage(t, ctx, m.Name); !strings.Contains(check, "ibx will install:") {
		t.Errorf("the check says %q, want what ibx would install", check)
	}
	page, err := chromedp.Run(ctx, chromedp.Text(chromedp.ID("content")))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"started without an interactive terminal", "ibx machine add " + m.Name} {
		if !strings.Contains(page, want) {
			t.Errorf("the page doesn't say %q\n%s", want, page)
		}
	}
	if n, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.querySelectorAll("#approve-add, #decline-add").length`)); err != nil || n != 0 {
		t.Errorf("the page offers %d buttons that add the Machine: %v", n, err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	if inList(machineList(t, s.ibx, s.sender), m.Name) {
		t.Error("the Machine joined the Pool from a dashboard without a terminal")
	}
}
