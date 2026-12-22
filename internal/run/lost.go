package run

import (
	"errors"
	"fmt"
	"time"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/chooser"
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
	r.copyFailedOn = ""
	r.leaveOut(chooser.Machine{Name: m.Name, Unreachable: "ibx lost contact with it during this Run"})
	report.Say(fmt.Sprintf("lost contact with the Machine %s %s ago. The Run %s is Repeatable, so it starts again on another Machine, and the output so far came from the lost attempt. ibx stops that attempt when it next reaches %[1]s, and none of its changed files come back.",
		m.Name, silent, id))
	r.entry.Error = cause.Error()
	return r.again(pool, m)
}

func (r *remoteRun) moved(pool []remote.Machine, m remote.Machine, h helper.Helper, target checkoutsync.Target, result helper.Result) (int, error) {
	state := r.req.Dirs.State
	id := r.entry.Run
	if !m.Here {
		if err := lost.Remember(state, lost.Run{Run: id, Machine: m.Name, Mirror: target.Mirror}); err != nil {
			return 0, err
		}
		r.discardLost(m, h)
	}
	if err := r.forget(); err != nil {
		return 0, err
	}
	r.copyFailedOn = ""
	r.leaveOut(chooser.Machine{Name: m.Name, GivenBack: result.Program + " started there"})
	r.entry.Moved = true
	r.entry.Error = fmt.Sprintf("%s started on %s, and the Run is Repeatable, so it moved to another Machine", result.Program, m.Name)
	report.Say(fmt.Sprintf("%s started on the Machine %s, so ibx stopped the Repeatable Run %s there to give the Machine back, and starts it again on another Machine. The output so far came from the stopped attempt, and none of its changed files come back.",
		result.Program, m.Name, id))
	return r.again(pool, m)
}

func (r *remoteRun) again(pool []remote.Machine, left remote.Machine) (int, error) {
	state := r.req.Dirs.State
	id := r.entry.Run
	r.entry.End = time.Now()
	if err := runlog.Append(state, hideEntry(*r.entry, r.secrets)); err != nil {
		report.Say("the Run's attempt on " + left.Name + " went unlogged: " + err.Error())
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
	return r.fresh(pool)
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
