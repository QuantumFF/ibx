package run

import (
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/QuantumFF/ibx/internal/chooser"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/report"
)

const statusEvery = 30 * time.Second

type waiting struct {
	run    *remoteRun
	began  time.Time
	joined map[string]helper.Helper
	said   time.Time
	place  string
}

type place struct {
	machine  string
	position int
}

func (w *waiting) wait(pool []remote.Machine, helpers []helper.Helper, choice chooser.Choice) {
	entry := helper.Waiting{Run: w.run.entry.Run, Command: w.run.req.Command, Checkout: w.run.checkout.Root, From: w.run.entry.Sender}
	places := make([]place, len(pool))
	var wg sync.WaitGroup
	for i, m := range pool {
		h := helpers[i]
		if w.run.needs.Short || !slices.Contains(choice.Full, m.Name) || h.Path == "" {
			if left, ok := w.joined[m.Name]; ok {
				delete(w.joined, m.Name)
				wg.Go(func() { _ = left.Leave(entry.Run) })
			}
			continue
		}
		w.joined[m.Name] = h
		wg.Go(func() {
			if r, err := h.Wait(entry); err == nil {
				places[i] = place{machine: m.Name, position: r.Ahead(entry.Run) + 1}
			}
		})
	}
	wg.Wait()
	places = slices.DeleteFunc(places, func(p place) bool { return p.position == 0 })
	w.say(places, choice.Reason)
}

func (w *waiting) say(places []place, reason string) {
	where := "not in any Machine's Queue yet, since none can take it now"
	switch {
	case w.run.needs.Short:
		where = "outside the Queues, since it is a short command, and it takes the first room a Machine has"
	case len(places) > 0:
		best := slices.MinFunc(places, func(a, b place) int { return a.position - b.position })
		where = fmt.Sprintf("number %d in the Queue of %s", best.position, best.machine)
	}
	if where == w.place && time.Since(w.said) < statusEvery {
		return
	}
	limit := fmt.Sprintf("after the wait limit of %s it goes to the least busy Machine with enough memory that its Run limit and Availability Rules allow", w.run.waitLimit)
	if w.run.needs.PastWaitLimit {
		limit = fmt.Sprintf("it is past the wait limit of %s, and it still won't break an Availability Rule or go where memory is too low", w.run.waitLimit)
	}
	report.Say(fmt.Sprintf("the Run %s has waited %s, %s; %s; %s", w.run.entry.Run, time.Since(w.began).Round(time.Second), where, limit, reason))
	w.place, w.said = where, time.Now()
}

func (w *waiting) waited() string {
	waited := time.Since(w.began).Round(time.Second)
	if w.run.needs.Short {
		return fmt.Sprintf("waited %s for room outside the Queues; ", waited)
	}
	if w.run.needs.PastWaitLimit {
		return fmt.Sprintf("waited %s in the Queue, past the wait limit of %s, so it went to the least busy Machine with enough memory; ", waited, w.run.waitLimit)
	}
	return fmt.Sprintf("waited %s in the Queue; ", waited)
}

func (w *waiting) leave() {
	var wg sync.WaitGroup
	for _, h := range w.joined {
		wg.Go(func() { _ = h.Leave(w.run.entry.Run) })
	}
	wg.Wait()
}
