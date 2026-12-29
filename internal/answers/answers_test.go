package answers_test

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/QuantumFF/ibx/internal/answers"
	"github.com/QuantumFF/ibx/internal/remote"
)

var laptop = remote.Machine{Name: "laptop"}

func answering(after time.Duration, value string, err error) func() (string, error) {
	return func() (string, error) {
		time.Sleep(after)
		return value, err
	}
}

func timed(l *answers.Latest[string], m remote.Machine, ask func() (string, error)) (string, time.Duration, error) {
	started := time.Now()
	value, err := l.Ask(m, "", ask)
	return value, time.Since(started), err
}

func TestAMachineThatHangsIsWaitedForOnceAndAskedOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l answers.Latest[string]
		var asked atomic.Int32
		hang := func() (string, error) {
			asked.Add(1)
			time.Sleep(2 * time.Minute)
			return "", errors.New("the connection closed")
		}
		_, took, err := timed(&l, laptop, hang)
		var unreachable *remote.UnreachableError
		if !errors.As(err, &unreachable) || !strings.Contains(err.Error(), "no answer within 3s") || took != 3*time.Second {
			t.Errorf("the first read took %s and said %v", took, err)
		}
		for range 5 {
			if _, took, err := timed(&l, laptop, hang); err == nil || took != 0 {
				t.Errorf("a later read took %s and said %v", took, err)
			}
			time.Sleep(2 * time.Second)
		}
		time.Sleep(90 * time.Second)
		if n := asked.Load(); n != 1 {
			t.Errorf("the Machine was asked %d times at once", n)
		}
		time.Sleep(time.Minute)
	})
}

func TestAFailureIsShownWhileTheMachineIsAskedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l answers.Latest[string]
		refused := errors.New("refused")
		if _, _, err := timed(&l, laptop, answering(time.Second, "", refused)); !errors.Is(err, refused) {
			t.Fatalf("the first read said %v", err)
		}
		if _, took, err := timed(&l, laptop, answering(time.Second, "back", nil)); !errors.Is(err, refused) || took != 0 {
			t.Errorf("the read after a failure took %s and said %v", took, err)
		}
		time.Sleep(2 * time.Second)
		if value, _, err := timed(&l, laptop, answering(time.Second, "now", nil)); value != "now" || err != nil {
			t.Errorf("a Machine that came back gave %q: %v", value, err)
		}
	})
}

func TestAnOldFailureIsForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l answers.Latest[string]
		_, _, _ = timed(&l, laptop, answering(0, "", errors.New("refused")))
		time.Sleep(time.Hour)
		if value, _, err := timed(&l, laptop, answering(time.Second, "now", nil)); value != "now" || err != nil {
			t.Errorf("a read an hour after a failure gave %q: %v", value, err)
		}
	})
}

func TestASlowAnswerIsShownOnceItComes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l answers.Latest[string]
		slow := answering(5*time.Second, "slow", nil)
		if _, _, err := timed(&l, laptop, slow); err == nil {
			t.Fatal("a read of a slow Machine waited for it")
		}
		time.Sleep(3 * time.Second)
		if value, took, err := timed(&l, laptop, slow); value != "slow" || err != nil || took != 0 {
			t.Errorf("the slow answer came as %q after %s: %v", value, took, err)
		}
		time.Sleep(10 * time.Second)
	})
}

func TestTheSenderIsAlwaysWaitedFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l answers.Latest[string]
		if value, _, err := timed(&l, remote.Machine{Name: "desk", Here: true}, answering(10*time.Second, "here", nil)); value != "here" || err != nil {
			t.Errorf("the Sender gave %q: %v", value, err)
		}
	})
}
