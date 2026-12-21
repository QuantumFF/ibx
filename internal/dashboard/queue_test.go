package dashboard_test

import (
	"encoding/json"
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
	mu      sync.Mutex
	queue   []run.Queued
	moves   []move
	trouble error
}

func (p *waitingPool) Queue() ([]run.Queued, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.queue), p.trouble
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

func TestTheQueueAPIGivesEachRunsPlaceAndWhyItWaits(t *testing.T) {
	s := open(t, newWaitingPool(), defaults())
	status, body := s.get(t, "/api/queue")
	var queue []map[string]any
	if err := json.Unmarshal([]byte(body), &queue); status != http.StatusOK || err != nil || len(queue) != 2 {
		t.Fatalf("/api/queue answered %d %q: %v", status, body, err)
	}
	second := queue[1]
	for key, want := range map[string]any{"machine": "desk", "position": 2.0, "run": "bb", "command": "make test", "from": "laptop", "reason": "desk is full, with 1 Run going and 1 waiting ahead in its Queue, and a limit of 1 Run"} {
		if second[key] != want {
			t.Errorf("the second Run's %s is %v, want %v", key, second[key], want)
		}
	}
	for _, key := range []string{"since", "checkout", "order"} {
		if _, ok := second[key]; !ok {
			t.Errorf("the second Run has no %s", key)
		}
	}
}

func TestAnEmptyQueueIsAnEmptyList(t *testing.T) {
	s := open(t, &waitingPool{}, defaults())
	if status, body := s.get(t, "/api/queue"); status != http.StatusOK || strings.TrimSpace(body) != "[]" {
		t.Errorf("/api/queue answered %d %q, want an empty list", status, body)
	}
}

func TestMovingARunMovesItInThePoolAndSaysWhereItWent(t *testing.T) {
	p := newWaitingPool()
	s := open(t, p, defaults())
	status, body := s.act(t, "/api/queue/move", map[string]any{"run": "bb", "position": 1})
	if status != http.StatusOK || strings.TrimSpace(body) != `{"notice":"Moved make test up to number 1"}` {
		t.Errorf("moving answered %d %q, want the status line's text", status, body)
	}
	status, body = s.act(t, "/api/queue/move", map[string]any{"run": "aa", "position": 2})
	if status != http.StatusOK || strings.TrimSpace(body) != `{"notice":"Moved make lint down to number 2"}` {
		t.Errorf("moving down answered %d %q, want the status line's text", status, body)
	}
	if want := []move{{"bb", 1}, {"aa", 2}}; !slices.Equal(p.moves, want) {
		t.Errorf("the dashboard moved %v, want %v", p.moves, want)
	}
}

func TestAMoveThatFailsSaysWhy(t *testing.T) {
	p := newWaitingPool()
	s := open(t, p, defaults())
	status, body := s.act(t, "/api/queue/move", map[string]any{"run": "gone", "position": 1})
	if status != http.StatusConflict || strings.TrimSpace(body) != "the Run gone isn't waiting in the Queue of any Machine in the Pool" {
		t.Errorf("moving a Run that isn't waiting answered %d %q, want %d and the reason", status, body, http.StatusConflict)
	}
	status, body = s.act(t, "/api/queue/move", map[string]any{"run": "bb", "position": "first"})
	if status != http.StatusBadRequest || !strings.Contains(body, "position") {
		t.Errorf("moving to a position that isn't a number answered %d %q, want %d and the reason", status, body, http.StatusBadRequest)
	}
	if want := []move{{"gone", 1}}; !slices.Equal(p.moves, want) {
		t.Errorf("the dashboard moved %v, want %v", p.moves, want)
	}
}

func TestAMoveFromAnotherSiteIsRefused(t *testing.T) {
	p := newWaitingPool()
	s := open(t, p, defaults())
	for name, origin := range map[string]string{"no Origin": "", "another site's Origin": "http://example.com"} {
		req, _ := http.NewRequest(http.MethodPost, s.root+"/api/queue/move", strings.NewReader(`{"run":"bb","position":1}`))
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := s.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("a move with %s answered %d, want %d", name, resp.StatusCode, http.StatusForbidden)
		}
	}
	if len(p.moves) != 0 {
		t.Errorf("moves from another site moved %v", p.moves)
	}
}

func TestTheOldMoveFormIsGone(t *testing.T) {
	s := open(t, newWaitingPool(), defaults())
	if status, _ := s.post(t, "/queue/move", url.Values{"run": {"bb"}, "position": {"1"}}); status != http.StatusNotFound && status != http.StatusMethodNotAllowed {
		t.Errorf("the old move form answered %d", status)
	}
}
