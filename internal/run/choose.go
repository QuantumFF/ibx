package run

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/chooser"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/setup"
	"github.com/QuantumFF/ibx/internal/silence"
)

const (
	answerWithin       = 4 * time.Second
	silentAnswerWithin = time.Second
	maxChoices         = 10
)

type answer struct {
	index  int
	helper helper.Helper
	state  chooser.Machine
	ok     bool
	setups []setup.Script
}

func (r *remoteRun) choose(pool []remote.Machine) (remote.Machine, helper.Helper, *reserved, error) {
	began := time.Now()
	q := &waiting{run: r, joined: map[string]helper.Helper{}, began: began}
	defer q.leave()
	r.needs.OthersStillUnreachable = false
	queued := false
	for round := 0; ; round++ {
		step := time.Now()
		states, helpers, setups := r.askAll(pool)
		if round == 0 {
			r.entry.Timing.Connect = runlog.Since(step)
		}
		r.needs.PastWaitLimit = time.Since(began) >= r.waitLimit
		m, h, held, choice, err := r.reserve(pool, states, helpers, setups)
		r.othersUnreachable = choice.OthersUnreachable
		if err != nil || held != nil {
			if queued {
				r.entry.Timing.Queue = runlog.Since(began)
				r.entry.Reason = q.waited() + r.entry.Reason
			}
			return m, h, held, err
		}
		if choice.GiveUp {
			return remote.Machine{}, helper.Helper{}, nil, errors.New(choice.Reason)
		}
		askAgain := choice.OthersUnreachable && !r.needs.OthersStillUnreachable
		r.needs.OthersStillUnreachable = choice.OthersUnreachable
		if !askAgain && r.copyFailedOn != "" && len(choice.Full) == 0 && (!queued || r.needs.PastWaitLimit) {
			return remote.Machine{}, helper.Helper{}, nil, errors.New(choice.Reason)
		}
		places := q.join(pool, helpers, choice)
		if !askAgain || len(places) > 0 {
			queued = true
			q.say(places, choice.Reason)
		}
		time.Sleep(helper.RenewWaitEvery)
	}
}

func (r *remoteRun) askAll(pool []remote.Machine) ([]chooser.Machine, []helper.Helper, [][]setup.Script) {
	state := r.req.Dirs.State
	answers := make(chan answer, len(pool))
	states := make([]chooser.Machine, len(pool))
	waitingFor := map[int]time.Duration{}
	for i, m := range pool {
		if left, ok := r.isLeftOut(m); ok {
			states[i] = left
			continue
		}
		waitingFor[i] = answerWithin
		if silence.Of(state, m.Name) {
			waitingFor[i] = silentAnswerWithin
		}
		states[i] = chooser.Machine{Name: m.Name, Unreachable: fmt.Sprintf("no answer within %s", waitingFor[i])}
		go func(run string) {
			a := r.ask(i, m, run)
			if a.state.Unreachable == "" {
				_ = silence.ForgetMachine(state, m.Name)
			}
			answers <- a
		}(r.entry.Run)
	}
	asked := maps.Clone(waitingFor)
	helpers := make([]helper.Helper, len(pool))
	setups := make([][]setup.Script, len(pool))
	began := time.Now()
	usable := false
	for len(waitingFor) > 0 {
		var limit <-chan time.Time
		if usable {
			longest := slices.Max(slices.Collect(maps.Values(waitingFor)))
			limit = time.After(longest - time.Since(began))
		}
		select {
		case a := <-answers:
			states[a.index], helpers[a.index], setups[a.index] = a.state, a.helper, a.setups
			usable = usable || a.ok
			delete(waitingFor, a.index)
			continue
		case <-limit:
		}
		break
	}
	for i := range asked {
		if states[i].Unreachable != "" {
			_ = silence.Remember(state, pool[i].Name)
		}
	}
	return states, helpers, setups
}

func (r *remoteRun) reserve(pool []remote.Machine, states []chooser.Machine, helpers []helper.Helper, setups [][]setup.Script) (remote.Machine, helper.Helper, *reserved, chooser.Choice, error) {
	for range maxChoices {
		for i, m := range pool {
			if left, ok := r.isLeftOut(m); ok {
				states[i] = left
			}
		}
		choice := chooser.Choose(r.needs, states)
		r.entry.Reason = r.shortNote() + choice.Reason
		if choice.Wait() {
			return remote.Machine{}, helper.Helper{}, nil, choice, nil
		}
		i := slices.IndexFunc(pool, func(m remote.Machine) bool { return m.Name == choice.Machine })
		if i < 0 {
			return remote.Machine{}, helper.Helper{}, nil, choice, fmt.Errorf("the Chooser chose %s, which isn't in the Pool", choice.Machine)
		}
		seen := states[i].Runs + states[i].Ahead
		reservation, err := helpers[i].Reserve(r.entry.Run, seen, r.needs.Short)
		switch {
		case err != nil:
			states[i] = chooser.Machine{Name: pool[i].Name, Unreachable: err.Error()}
		case reservation.Refused != "":
			failed, allowed := states[i].SetupFailed, states[i].Allowed
			states[i] = r.machineState(pool[i], r.entry.Run, reservation.Report, states[i].Mirror)
			states[i].SetupFailed, states[i].Allowed = failed, allowed
			if states[i].Runs+states[i].Ahead <= seen {
				states[i].Refused = reservation.Refused
			}
		default:
			if _, ok := r.isLeftOut(pool[i]); ok {
				id := r.entry.Run
				releaseSoon(func() { _ = helpers[i].Release(id) })
				continue
			}
			r.entry.Machine = pool[i].Name
			r.needed = setups[i]
			return pool[i], helpers[i], keepReserved(helpers[i], r.entry.Run, seen, r.needs.Short), choice, nil
		}
	}
	return remote.Machine{}, helper.Helper{}, nil, chooser.Choice{}, fmt.Errorf("the Machines took other Runs each of the %d times ibx chose one; %s", maxChoices, r.entry.Reason)
}

func (r *remoteRun) ask(index int, m remote.Machine, run string) answer {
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
	a.state = r.machineState(m, run, report, r.mirrorOn(m, h))
	a.state.Allowed = r.allowedOn(m)
	if !m.Here {
		a.setups, a.state.SetupFailed = r.setupsFor(report.Setups)
	}
	return a
}

func (r *remoteRun) machineState(m remote.Machine, run string, report helper.Report, mirror chooser.Mirror) chooser.Machine {
	state := chooserMachine(m.Name, report, r.ahead(run, report), mirror)
	state.Here = m.Here
	return state
}

func chooserMachine(name string, report helper.Report, ahead int, mirror chooser.Mirror) chooser.Machine {
	return chooser.Machine{
		Name:            name,
		OS:              report.OS,
		Arch:            report.Arch,
		Cores:           report.Cores,
		Load:            report.Load,
		MemoryTotal:     report.Memory.Total,
		MemoryAvailable: report.Memory.Available,
		Runs:            report.Going(),
		Ahead:           ahead,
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

func keepReserved(h helper.Helper, run string, seen int, short bool) *reserved {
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
				_, _ = h.Reserve(run, seen, short)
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

func (r *remoteRun) ahead(run string, report helper.Report) int {
	if r.needs.Short {
		return 0
	}
	return report.Ahead(run)
}

func (r *remoteRun) shortNote() string {
	if r.short == "" {
		return ""
	}
	return "a short command, since " + r.short + ", so it skips the Queue; "
}
