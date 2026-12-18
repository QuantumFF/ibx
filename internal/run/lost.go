package run

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/lost"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/report"
	"github.com/QuantumFF/ibx/internal/runlog"
)

func (r *remoteRun) lost(pool []remote.Machine, m remote.Machine, target checkoutsync.Target, cause *helper.LostError) (int, error) {
	state := r.req.Dirs.State
	id := r.entry.Run
	if err := lost.Remember(state, lost.Run{Run: id, Machine: m.Name, Mirror: target.Mirror}); err != nil {
		return 0, err
	}
	if err := r.forget(); err != nil {
		return 0, err
	}
	r.entry.Lost = true
	silent := cause.Silent.Round(time.Second)
	if !r.repeatable {
		report.Say(fmt.Sprintf("lost contact with the Machine %s %s ago. The Run %s isn't Repeatable, so ibx didn't start it again. It may have partly finished on %s, and none of its changed files came back. ibx stops it when it next reaches %[4]s.",
			m.Name, silent, id, m.Name))
		return report.LostRun, nil
	}
	report.Say(fmt.Sprintf("lost contact with the Machine %s %s ago. The Run %s is Repeatable, so it starts again on another Machine, and the output so far came from the lost attempt. ibx stops that attempt when it next reaches %[1]s, and none of its changed files come back.",
		m.Name, silent, id))
	r.entry.End = time.Now()
	r.entry.Error = cause.Error()
	if err := runlog.Append(state, hideEntry(*r.entry, r.secrets)); err != nil {
		report.Say("the lost Run went unlogged: " + err.Error())
	}
	r.id = newID()
	*r.entry = runlog.Entry{
		Kind:     runlog.KindRun,
		Run:      r.id,
		Start:    time.Now(),
		Command:  r.entry.Command,
		Dir:      r.entry.Dir,
		Sender:   r.entry.Sender,
		Agent:    r.entry.Agent,
		Checkout: r.entry.Checkout,
		Project:  r.entry.Project,
		Repeats:  id,
		Timing:   &runlog.Timing{},
	}
	return r.fresh(slices.DeleteFunc(slices.Clone(pool), func(p remote.Machine) bool { return p.Name == m.Name }))
}

func (r *remoteRun) discardLost(m remote.Machine, h helper.Helper) (holdsLostFiles bool) {
	state := r.req.Dirs.State
	runs, err := lost.On(state, m.Name)
	if err != nil {
		report.Say(err.Error())
		return false
	}
	mine := checkoutsync.MirrorPath(r.req.Dirs.Mirrors, r.checkout)
	for _, run := range runs {
		deleted, err := h.Discard(run.Run, run.Mirror)
		if err == nil && deleted {
			err = errors.Join(
				checkoutsync.ForgetMirror(state, m.Name, run.Mirror),
				mirrors.Forget(state, m.Name, []string{run.Mirror}),
				lost.Forget(state, run.Run),
			)
			if err == nil {
				continue
			}
		}
		holdsLostFiles = holdsLostFiles || run.Mirror == mine
	}
	return holdsLostFiles
}
