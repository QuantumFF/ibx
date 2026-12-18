package dashboard_test

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/run"
)

type move struct {
	run      string
	position int
}

type waitingPool struct {
	pool
	mu    sync.Mutex
	queue []run.Queued
	moves []move
}

func (p *waitingPool) Queue() ([]run.Queued, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.queue), nil
}

func (p *waitingPool) MoveInQueue(id string, position int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.moves = append(p.moves, move{id, position})
	if id == "gone" {
		return errors.New("the Run gone isn't waiting in the Queue of any Machine in the Pool")
	}
	return nil
}

func queued(machine string, position int, id, command, reason string) run.Queued {
	return run.Queued{Machine: machine, Position: position, Reason: reason, Waiting: helper.Waiting{Run: id, Command: command, From: "laptop", Since: time.Now()}}
}

func newWaitingPool() *waitingPool {
	return &waitingPool{queue: []run.Queued{
		queued("desk", 1, "aa", "make lint", "desk is full, with 1 Run going and a limit of 1 Run"),
		queued("desk", 2, "bb", "make test", "desk is full, with 1 Run going and 1 waiting ahead in its Queue, and a limit of 1 Run"),
	}}
}

func TestTheQueuePageShowsEachRunsPlaceAndWhyItWaits(t *testing.T) {
	s := open(t, newWaitingPool(), defaults())
	status, body := s.get(t, "/queue")
	if status != http.StatusOK {
		t.Fatalf("/queue answered %d\n%s", status, body)
	}
	for _, want := range []string{"Number 1", "make lint", "Number 2", "make test", "Why it waits: desk is full, with 1 Run going and 1 waiting ahead in its Queue", `id="move-up-desk-bb"`, `id="move-down-desk-aa"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the Queue page doesn't say %q\n%s", want, body)
		}
	}
}

func TestMovingARunMovesItInThePoolAndGoesBackToTheQueue(t *testing.T) {
	p := newWaitingPool()
	s := open(t, p, defaults())
	status, to := s.redirect(t, "/queue/move", url.Values{"run": {"bb"}, "position": {"1"}})
	if status != http.StatusSeeOther || to != "/queue" {
		t.Errorf("moving answered %d to %q, want %d to /queue", status, to, http.StatusSeeOther)
	}
	if want := []move{{"bb", 1}}; !slices.Equal(p.moves, want) {
		t.Errorf("the dashboard moved %v, want %v", p.moves, want)
	}
}

func TestAMoveThatFailsSaysWhy(t *testing.T) {
	p := newWaitingPool()
	s := open(t, p, defaults())
	if status, _ := s.redirect(t, "/queue/move", url.Values{"run": {"gone"}, "position": {"1"}}); status != http.StatusConflict {
		t.Errorf("moving a Run that isn't waiting answered %d, want %d", status, http.StatusConflict)
	}
	if status, _ := s.redirect(t, "/queue/move", url.Values{"run": {"bb"}, "position": {"first"}}); status != http.StatusBadRequest {
		t.Errorf("moving to a position that isn't a number answered %d, want %d", status, http.StatusBadRequest)
	}
	if want := []move{{"gone", 1}}; !slices.Equal(p.moves, want) {
		t.Errorf("the dashboard moved %v, want %v", p.moves, want)
	}
}

func TestAMoveFromAnotherSiteIsRefused(t *testing.T) {
	p := newWaitingPool()
	s := open(t, p, defaults())
	req, _ := http.NewRequest(http.MethodPost, s.root+"/queue/move", strings.NewReader("run=bb&position=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden || len(p.moves) != 0 {
		t.Errorf("a move without the page's Origin answered %d and moved %v", resp.StatusCode, p.moves)
	}
}
