package run

import (
	"errors"
	"fmt"
	"time"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/chooser"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/setup"
)

const answerWithin = 4 * time.Second

type answer struct {
	index  int
	helper helper.Helper
	state  chooser.Machine
	ok     bool
	setups []setup.Script
}

func (r *remoteRun) choose(pool []remote.Machine) (remote.Machine, helper.Helper, error) {
	step := time.Now()
	answers := make(chan answer, len(pool))
	for i, m := range pool {
		go func() { answers <- r.ask(i, m) }()
	}
	states := make([]chooser.Machine, len(pool))
	helpers := make([]helper.Helper, len(pool))
	setups := make([][]setup.Script, len(pool))
	for i, m := range pool {
		states[i] = chooser.Machine{Name: m.Name, Unreachable: fmt.Sprintf("no answer within %s", answerWithin)}
	}
	limit := time.After(answerWithin)
	expired, usable := false, false
	for waiting := len(pool); waiting > 0 && (!expired || !usable); {
		select {
		case a := <-answers:
			states[a.index], helpers[a.index], setups[a.index] = a.state, a.helper, a.setups
			usable = usable || a.ok
			waiting--
		case <-limit:
			expired, limit = true, nil
		}
	}
	r.entry.Timing.Connect = runlog.Since(step)
	choice := chooser.Choose(r.needs, states)
	r.entry.Reason = choice.Reason
	if choice.Wait() {
		return remote.Machine{}, helper.Helper{}, errors.New(choice.Reason)
	}
	for i, m := range pool {
		if m.Name == choice.Machine {
			r.entry.Machine = m.Name
			r.needed = setups[i]
			return m, helpers[i], nil
		}
	}
	return remote.Machine{}, helper.Helper{}, fmt.Errorf("the Chooser chose %s, which isn't in the Pool", choice.Machine)
}

func (r *remoteRun) ask(index int, m remote.Machine) answer {
	a := answer{index: index, state: chooser.Machine{Name: m.Name}}
	h, err := install(m, r.req.Dirs)
	if err != nil {
		a.state = refused(m.Name, err)
		return a
	}
	keys := make([]string, len(r.scripts))
	for i, s := range r.scripts {
		keys[i] = s.Mark.Key
	}
	report, err := h.Report(keys...)
	if err != nil {
		a.state = refused(m.Name, err)
		return a
	}
	a.helper, a.ok = h, true
	a.state = chooser.Machine{
		Name:            m.Name,
		OS:              report.OS,
		Arch:            report.Arch,
		Cores:           report.Cores,
		Load:            report.Load,
		MemoryTotal:     report.Memory.Total,
		MemoryAvailable: report.Memory.Available,
		Runs:            report.Going(),
		Paused:          report.Settings.Paused,
		RunLimit:        report.Settings.RunLimit,
		Mirror:          r.mirrorOn(m, h),
	}
	a.setups, a.state.SetupFailed = r.setupsFor(report.Setups)
	return a
}

func refused(name string, err error) chooser.Machine {
	var unsupported *helper.UnsupportedError
	if errors.As(err, &unsupported) {
		return chooser.Machine{Name: name, Unsupported: unsupported.Error()}
	}
	return chooser.Machine{Name: name, Unreachable: err.Error()}
}

func (r *remoteRun) mirrorOn(m remote.Machine, h helper.Helper) chooser.Mirror {
	target, err := r.target(m, h)
	if err != nil {
		return chooser.MirrorMissing
	}
	sent, err := mirrors.Remembered(r.req.Dirs.State, m.Name, mirrors.Sent{Checkout: r.checkout.Root, Mirror: target.Mirror})
	if err != nil || !sent {
		return chooser.MirrorMissing
	}
	state, err := checkoutsync.StateOf(target)
	switch {
	case err != nil || !state.Synced:
		return chooser.MirrorMissing
	case state.Changed > 0:
		return chooser.MirrorBehind
	}
	return chooser.MirrorCurrent
}
