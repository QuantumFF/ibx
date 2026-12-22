package run

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/runlog"
)

func (r *remoteRun) push(target checkoutsync.Target) (checkoutsync.Pushed, error) {
	began := time.Now()
	defer func() { r.entry.Timing.Push = runlog.Since(began) }()
	pushed, err := checkoutsync.Push(target)
	var first *checkoutsync.CopyError
	if !errors.As(err, &first) || time.Since(began) > helper.LostAfter/4 {
		return pushed, err
	}
	pushed, err = checkoutsync.Push(target)
	if err != nil {
		return pushed, fmt.Errorf("the second copy failed too: %w", err)
	}
	r.entry.Reason += "; the first copy failed: " + oneLine(first)
	return pushed, nil
}

func (r *remoteRun) copyFailed(pool []remote.Machine, m remote.Machine, cause error) (int, error) {
	r.copyFailedOn = m.Name
	r.leaveOut(m, "the copy to it failed: "+oneLine(cause))
	r.entry.Error = cause.Error()
	return r.again(pool, m)
}

func (r *remoteRun) leaveOut(m remote.Machine, why string) {
	if r.leftOut == nil {
		r.leftOut = map[string]string{}
	}
	r.leftOut[m.Name] = why
}

func oneLine(err error) string {
	return strings.Join(strings.Fields(err.Error()), " ")
}
