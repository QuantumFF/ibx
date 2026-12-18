package run

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/chooser"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/setup"
)

const (
	answerWithin = 4 * time.Second
	maxChoices   = 10
)

type answer struct {
	index  int
	helper helper.Helper
	state  chooser.Machine
	ok     bool
	setups []setup.Script
}

func (r *remoteRun) choose(pool []remote.Machine) (remote.Machine, helper.Helper, *reserved, error) {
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
	for range maxChoices {
		choice := chooser.Choose(r.needs, states)
		r.entry.Reason = choice.Reason
		if choice.Wait() {
			return remote.Machine{}, helper.Helper{}, nil, errors.New(choice.Reason)
		}
		i := slices.IndexFunc(pool, func(m remote.Machine) bool { return m.Name == choice.Machine })
		if i < 0 {
			return remote.Machine{}, helper.Helper{}, nil, fmt.Errorf("the Chooser chose %s, which isn't in the Pool", choice.Machine)
		}
		reservation, err := helpers[i].Reserve(r.entry.Run, states[i].Runs)
		switch {
		case err != nil:
			states[i] = chooser.Machine{Name: pool[i].Name, Unreachable: err.Error()}
		case reservation.Refused != "":
			seen, failed, allowed := states[i].Runs, states[i].SetupFailed, states[i].Allowed
			states[i] = machineState(pool[i].Name, reservation.Report, states[i].Mirror)
			states[i].SetupFailed, states[i].Allowed = failed, allowed
			if states[i].Runs <= seen {
				states[i].Refused = reservation.Refused
			}
		default:
			r.entry.Machine = pool[i].Name
			r.needed = setups[i]
			return pool[i], helpers[i], keepReserved(helpers[i], r.entry.Run, states[i].Runs), nil
		}
	}
	return remote.Machine{}, helper.Helper{}, nil, fmt.Errorf("the Machines took other Runs each of the %d times ibx chose one; %s", maxChoices, r.entry.Reason)
}

func (r *remoteRun) ask(index int, m remote.Machine) answer {
	a := answer{index: index, state: chooser.Machine{Name: m.Name}}
	h, err := install(m, r.req.Dirs)
	if err != nil {
		a.state = refused(m.Name, err)
		return a
	}
	if r.discardLost(m, h) {
		a.state = chooser.Machine{Name: m.Name, Unreachable: "the Mirror that a lost Run changed there is still in use, so ibx couldn't delete it"}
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
	a.state = machineState(m.Name, report, r.mirrorOn(m, h))
	a.state.Allowed = r.allowedOn(m)
	if !m.Here {
		a.setups, a.state.SetupFailed = r.setupsFor(report.Setups)
	}
	return a
}

func machineState(name string, report helper.Report, mirror chooser.Mirror) chooser.Machine {
	return chooser.Machine{
		Name:            name,
		OS:              report.OS,
		Arch:            report.Arch,
		Cores:           report.Cores,
		Load:            report.Load,
		MemoryTotal:     report.Memory.Total,
		MemoryAvailable: report.Memory.Available,
		Runs:            report.Going(),
		Paused:          report.Settings.Paused,
		RunLimit:        report.Settings.RunLimit,
		Mirror:          mirror,

		InUse:                 report.InUse,
		OnBattery:             report.Power.Battery && !report.Power.Plugged,
		Running:               report.Running,
		OnlyWhenIdle:          report.Settings.OnlyWhenIdle,
		OnlyWhenPluggedIn:     report.Settings.OnlyWhenPluggedIn,
		OnlyWhenOthersAreFull: report.Settings.OnlyWhenOthersAreFull.Applies(report.InUse),
	}
}

func refused(name string, err error) chooser.Machine {
	var unsupported *helper.UnsupportedError
	if errors.As(err, &unsupported) {
		return chooser.Machine{Name: name, Unsupported: unsupported.Error()}
	}
	return chooser.Machine{Name: name, Unreachable: err.Error()}
}

func (r *remoteRun) mirrorOn(m remote.Machine, h helper.Helper) chooser.Mirror {
	if m.Here {
		return chooser.MirrorCurrent
	}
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

type reserved struct {
	helper helper.Helper
	run    string
	stop   chan struct{}
	done   chan struct{}
}

func keepReserved(h helper.Helper, run string, seen int) *reserved {
	k := &reserved{helper: h, run: run, stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(k.done)
		tick := time.NewTicker(helper.RenewReservationEvery)
		defer tick.Stop()
		for {
			select {
			case <-k.stop:
				return
			case <-tick.C:
				_, _ = h.Reserve(run, seen)
			}
		}
	}()
	return k
}

func (k *reserved) end() {
	select {
	case <-k.stop:
	default:
		close(k.stop)
	}
	<-k.done
}

func (k *reserved) release() {
	k.end()
	_ = k.helper.Release(k.run)
}
