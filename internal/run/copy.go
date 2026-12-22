package run

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/chooser"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/report"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/stalls"
)

func (r *remoteRun) push(target checkoutsync.Target) (checkoutsync.Pushed, error) {
	began := time.Now()
	defer func() { r.entry.Timing.Push = runlog.Since(began) }()
	pushed, err := checkoutsync.Push(target)
	var first *checkoutsync.CopyError
	if !errors.As(err, &first) || stalled(first) {
		return pushed, err
	}
	pushed, err = checkoutsync.Push(target)
	if err != nil {
		return pushed, fmt.Errorf("the second copy failed too: %w", err)
	}
	r.entry.Reason += "; the first copy failed: " + oneLine(first)
	return pushed, nil
}

func stalled(e *checkoutsync.CopyError) bool {
	return e.Took > helper.LostAfter/4
}

func stallOn(state string, m remote.Machine) (stalls.Stall, bool) {
	if m.Here {
		return stalls.Stall{}, false
	}
	return stalls.Current(state, m.Name)
}

func (r *remoteRun) rememberStall(m remote.Machine, uncopied *checkoutsync.CopyError) {
	if !stalled(uncopied) {
		return
	}
	if err := stalls.Remember(r.req.Dirs.State, m.Name, oneLine(uncopied)); err != nil {
		report.Say("the stalled copy to " + m.Name + " went unrecorded, so the next Run tries it again: " + err.Error())
	}
}

func (r *remoteRun) nextTry(pool []remote.Machine) string {
	var out []string
	for _, m := range pool {
		if s, found := stallOn(r.req.Dirs.State, m); found {
			out = append(out, m.Name+" until "+s.Until())
		}
	}
	if len(out) == 0 {
		return "the next command tries the other Machines again"
	}
	return "after a stalled copy ibx leaves out " + strings.Join(out, " and ") + ", and tries again after that"
}

func releaseSoon(held *reserved) {
	released := make(chan struct{})
	go func() {
		defer close(released)
		held.release()
	}()
	select {
	case <-released:
	case <-time.After(answerWithin):
	}
}

func (r *remoteRun) copyFailed(pool []remote.Machine, m remote.Machine, cause error) (int, error) {
	r.copyFailedOn = m.Name
	r.leaveOut(chooser.Machine{Name: m.Name, Unreachable: "the copy to it failed: " + oneLine(cause)})
	r.entry.Error = cause.Error()
	return r.again(pool, m)
}

func (r *remoteRun) isLeftOut(m remote.Machine) (chooser.Machine, bool) {
	if left, ok := r.leftOut[m.Name]; ok {
		return left, true
	}
	s, found := stallOn(r.req.Dirs.State, m)
	return chooser.Machine{Name: m.Name, Unreachable: s.Why()}, found
}

func (r *remoteRun) leaveOut(m chooser.Machine) {
	if r.leftOut == nil {
		r.leftOut = map[string]chooser.Machine{}
	}
	r.leftOut[m.Name] = m
}

func oneLine(err error) string {
	return strings.Join(strings.Fields(err.Error()), " ")
}
