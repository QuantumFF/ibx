package main_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

type shownWaiting struct {
	Run      string `json:"run"`
	Position string `json:"position"`
	Command  string `json:"command"`
	Reason   string `json:"reason"`
}

const readQueue = `[...document.querySelectorAll("[data-queued]")].map(r => ({
	run: r.dataset.queued,
	position: r.querySelector("[data-position]").textContent,
	command: r.querySelector("[data-command]").textContent,
	reason: r.querySelector("[data-reason]").textContent,
}))`

func queueOrder(t *testing.T, q *queued) []string {
	t.Helper()
	var order []string
	for _, line := range queueLines(t, q.ibx, q.sender) {
		if fields := strings.Split(line, "\t"); len(fields) >= 7 {
			order = append(order, fields[1]+" "+fields[len(fields)-1])
		}
	}
	return order
}

func pageOrder(t *testing.T, shown []shownWaiting) []string {
	t.Helper()
	var order []string
	for _, w := range shown {
		order = append(order, strings.TrimPrefix(w.Position, "Number ")+" "+w.Command)
	}
	return order
}

func waitForOrder(t *testing.T, q *queued, ctx context.Context, want []string) {
	t.Helper()
	waitUntil(t, "ibx queue to list "+strings.Join(want, ", "), 30*time.Second, func() bool { return slices.Equal(queueOrder(t, q), want) })
	waitUntil(t, "the page to show "+strings.Join(want, ", "), 30*time.Second, func() bool {
		shown, err := chromedp.Run(ctx, chromedp.Evaluate[[]shownWaiting](readQueue))
		return err == nil && slices.Equal(pageOrder(t, shown), want)
	})
}

func focusedID(t *testing.T, ctx context.Context) string {
	t.Helper()
	id, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.activeElement.id`))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func waitForNotice(t *testing.T, ctx context.Context, want string) {
	t.Helper()
	waitUntil(t, "the status line to say "+want, 30*time.Second, func() bool {
		said, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.getElementById("notice").textContent`))
		return err == nil && said == want
	})
	if role, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.getElementById("notice").getAttribute("role")`)); err != nil || role != "status" {
		t.Errorf("the status line has the role %q, want status so a screen reader announces it: %v", role, err)
	}
}

func TestTheQueuePageShowsWhatIbxQueueListsAndFollowsIt(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	q := newQueued(t, map[string]string{"a.txt": "a\n"})
	holdMachine(t, q)
	for _, command := range []string{"echo second", "echo third"} {
		startRun(t, q.ibx, q.sender, q.checkout, command)
		waitUntil(t, "the Run "+command+" to wait", 30*time.Second, func() bool {
			id, _ := waitingRun(t, q.ibx, q.sender, command)
			return id != ""
		})
	}
	waitForTerminal := []string{"1 echo second", "2 echo third"}
	if order := queueOrder(t, q); !slices.Equal(order, waitForTerminal) {
		t.Fatalf("ibx queue lists %q, want %q", order, waitForTerminal)
	}
	third, _ := waitingRun(t, q.ibx, q.sender, "echo third")

	d := startDashboard(t, q.sender, q.ibx)
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page(t, "/queue")), chromedp.WaitVisible(chromedp.CSS(`[data-queued="`+third+`"]`))); err != nil {
		t.Fatalf("opening the Queue page: %v", err)
	}
	waitForOrder(t, q, ctx, waitForTerminal)
	shown, err := chromedp.Run(ctx, chromedp.Evaluate[[]shownWaiting](readQueue))
	if err != nil {
		t.Fatal(err)
	}
	if reason := shown[1].Reason; !strings.HasPrefix(reason, "Why it waits: "+q.machine.Name+" is full, with 1 Run going and 1 waiting ahead in its Queue") {
		t.Errorf("the page gives the reason %q for the second Run in the Queue", reason)
	}

	if err := chromedp.Do(ctx, chromedp.KeyEvent("\t"), chromedp.KeyEvent("\r")); err != nil {
		t.Fatal(err)
	}
	if focused, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.activeElement.id`)); err != nil || focused != "content" {
		t.Errorf("Tab then Enter put the focus on %q, want the skip link to move it to the content: %v", focused, err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)

	if exit, _, stderr := run(t, q.sender.Command(q.ibx, "queue", "move", third, "1")); exit != 0 {
		t.Fatalf("ibx queue move exited %d\nstderr %q", exit, stderr)
	}
	waitForOrder(t, q, ctx, []string{"1 echo third", "2 echo second"})

	down := "move-down-" + q.machine.Name + "-" + third
	if err := chromedp.Do(ctx, chromedp.Focus(chromedp.ID(down)), chromedp.KeyEvent("\r")); err != nil {
		t.Fatal(err)
	}
	waitForOrder(t, q, ctx, []string{"1 echo second", "2 echo third"})
	waitForNotice(t, ctx, "Moved echo third down to number 2")
	time.Sleep(3 * time.Second)
	if focused := focusedID(t, ctx); focused != down {
		t.Errorf("after moving by keyboard and a live update, the focus is on %q, want %q", focused, down)
	}
	if disabled, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.getElementById("`+down+`").getAttribute("aria-disabled")`)); err != nil || disabled != "true" {
		t.Errorf("the last Run's Move down button has aria-disabled %q, want true: %v", disabled, err)
	}
	checkControlContrast(t, ctx, down)

	first := "move-first-" + q.machine.Name + "-" + third
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.ID(first))); err != nil {
		t.Fatal(err)
	}
	waitForOrder(t, q, ctx, []string{"1 echo third", "2 echo second"})
	waitForNotice(t, ctx, "Moved echo third up to number 1")
	if focused := focusedID(t, ctx); focused != first {
		t.Errorf("after moving by pointer, the focus is on %q, want %q", focused, first)
	}

	if err := chromedp.Cancel(ctx); err != nil {
		t.Fatalf("closing the browser: %v", err)
	}
	select {
	case err := <-d.done:
		if err != nil {
			t.Errorf("ibx dashboard ended with %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Error("ibx dashboard still runs after the Queue page closed")
	}
}
