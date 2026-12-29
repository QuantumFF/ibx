package answers

import (
	"fmt"
	"sync"
	"time"

	"github.com/QuantumFF/ibx/internal/remote"
)

const (
	within        = 3 * time.Second
	rememberedFor = time.Minute
)

type Patience[T any] func(m remote.Machine, about string, ask func() (T, error)) (T, error)

func InFull[T any](_ remote.Machine, _ string, ask func() (T, error)) (T, error) {
	return ask()
}

type Latest[T any] struct {
	mu        sync.Mutex
	questions map[question]*asked[T]
}

type question struct {
	machine string
	about   string
}

type asked[T any] struct {
	going *attempt[T]
	last  *attempt[T]
}

type attempt[T any] struct {
	started  time.Time
	finished time.Time
	done     chan struct{}
	value    T
	err      error
}

func (a *attempt[T]) keptReadersWaiting() bool {
	return a.err != nil || a.finished.Sub(a.started) >= within
}

func (a *attempt[T]) recent() bool {
	return time.Since(a.finished) < rememberedFor
}

func (l *Latest[T]) Ask(m remote.Machine, about string, ask func() (T, error)) (T, error) {
	if m.Here {
		return ask()
	}
	going, last := l.join(question{m.Name, about}, ask)
	if last != nil {
		return last.value, last.err
	}
	select {
	case <-going.done:
		return going.value, going.err
	case <-time.After(time.Until(going.started.Add(within))):
		var none T
		return none, &remote.UnreachableError{Machine: m.Name, Detail: fmt.Sprintf("no answer within %s", within)}
	}
}

func (l *Latest[T]) join(q question, ask func() (T, error)) (going, last *attempt[T]) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.forgetOld()
	if l.questions == nil {
		l.questions = map[question]*asked[T]{}
	}
	a := l.questions[q]
	if a == nil {
		a = &asked[T]{}
		l.questions[q] = a
	}
	if a.going == nil {
		a.going = &attempt[T]{started: time.Now(), done: make(chan struct{})}
		go l.finish(q, a.going, ask)
	}
	return a.going, a.last
}

func (l *Latest[T]) finish(q question, going *attempt[T], ask func() (T, error)) {
	going.value, going.err = ask()
	going.finished = time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if going.keptReadersWaiting() {
		l.questions[q] = &asked[T]{last: going}
	} else {
		delete(l.questions, q)
	}
	close(going.done)
}

func (l *Latest[T]) forgetOld() {
	for q, a := range l.questions {
		if a.last != nil && !a.last.recent() {
			a.last = nil
		}
		if a.last == nil && a.going == nil {
			delete(l.questions, q)
		}
	}
}
