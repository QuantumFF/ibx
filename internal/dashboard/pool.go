package dashboard

import (
	"net/url"
	"strconv"
	"time"

	"github.com/QuantumFF/ibx/internal/chooser"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/runlog"
)

type poolView struct {
	Period         period
	Machines       []machineCard
	Queue          []run.Queued
	QueueError     string
	Approvals      int
	ApprovalsError string
	stats
}

func (v poolView) Going() int {
	going := 0
	for _, m := range v.Machines {
		going += len(m.Current())
	}
	return going
}

func (v poolView) Busy() int {
	busy := 0
	for _, m := range v.Machines {
		if len(m.Current()) > 0 {
			busy++
		}
	}
	return busy
}

func (v poolView) Reached() int {
	reached := 0
	for _, m := range v.Machines {
		if m.Reached {
			reached++
		}
	}
	return reached
}

func (v poolView) Taking() int {
	taking := 0
	for _, m := range v.Machines {
		if m.Room == chooser.RoomFree {
			taking++
		}
	}
	return taking
}

func (v poolView) Paused() int {
	paused := 0
	for _, m := range v.Machines {
		if m.paused() {
			paused++
		}
	}
	return paused
}

func (v poolView) Cores() (free, all float64) {
	for _, m := range v.Machines {
		if r := m.Report; r != nil {
			all += float64(r.Cores)
			free += max(0, float64(r.Cores)-max(r.Load, float64(r.Going())))
		}
	}
	return free, all
}

func (v poolView) FreeCores() int {
	free, _ := v.Cores()
	return int(free)
}

func (v poolView) AllCores() int {
	_, all := v.Cores()
	return int(all)
}

func (v poolView) Oldest() time.Time {
	var oldest time.Time
	for _, q := range v.Queue {
		if oldest.IsZero() || q.Since.Before(oldest) {
			oldest = q.Since
		}
	}
	return oldest
}

func (v poolView) Waiting() int {
	seen := map[string]bool{}
	for _, q := range v.Queue {
		seen[q.Run] = true
	}
	return len(seen)
}

func loadPool(ops Operations, q url.Values) (any, error) {
	machines, err := ops.Machines()
	if err != nil {
		return nil, err
	}
	v := poolView{Period: periodNamed(q.Get("period"))}
	if v.Queue, err = ops.Queue(); err != nil {
		v.QueueError = err.Error()
	}
	if waiting, err := ops.Approvals(); err != nil {
		v.ApprovalsError = err.Error()
	} else {
		v.Approvals = len(waiting)
	}
	entries, err := ops.Log(runlog.Filter{})
	if err != nil {
		return nil, err
	}
	v.stats = gather(entries, v.Period, time.Now())
	for _, m := range machines {
		v.Machines = append(v.Machines, machineCard{MachineStatus: m, Stats: v.Machine(m.Name)})
	}
	return v, nil
}

type poolTools struct {
	Period  period
	Periods []period
}

func poolControls(_ Operations, q url.Values) (any, error) {
	return poolTools{Period: periodNamed(q.Get("period")), Periods: periods}, nil
}

type machineCard struct {
	run.MachineStatus
	Stats share
}

func (m machineCard) paused() bool {
	return m.Report != nil && m.Report.Settings.Paused
}

type badge struct {
	Label string
	Tone  string
}

func (m machineCard) Badge() badge {
	switch {
	case !m.Reached:
		return badge{"Unavailable", "bad"}
	case m.Room == chooser.RoomFree:
		return badge{"Taking Runs", "ok"}
	case m.Room == chooser.RoomFull:
		return badge{"Full", "busy"}
	case m.Room == chooser.RoomLater:
		return badge{"Holding off", "warn"}
	case m.paused():
		return badge{"Paused", "idle"}
	}
	return badge{"Not taking Runs", "bad"}
}

func (m machineCard) LoadPercent() int {
	if m.Report == nil || m.Report.Cores == 0 {
		return 0
	}
	return min(100, int(m.Report.Load/float64(m.Report.Cores)*100+0.5))
}

func (m machineCard) MemoryPercent() int {
	if m.Report == nil {
		return 0
	}
	return percent(int(m.MemoryUsed()>>20), int(m.Report.Memory.Total>>20))
}

func (m machineCard) MemoryUsed() uint64 {
	if m.Report == nil {
		return 0
	}
	return m.Report.Memory.Total - min(m.Report.Memory.Available, m.Report.Memory.Total)
}

func (m machineCard) Going() int {
	if m.Report == nil {
		return 0
	}
	return m.Report.Going()
}

func (m machineCard) Slots() int {
	if m.Report == nil {
		return 0
	}
	if m.Report.Settings.RunLimit > 0 {
		return m.Report.Settings.RunLimit
	}
	return m.Report.Cores
}

func (m machineCard) SlotsPercent() int {
	return min(100, percent(m.Going(), m.Slots()))
}

func (m machineCard) Rules() []string {
	if m.Report == nil {
		return nil
	}
	s := m.Report.Settings
	var rules []string
	if s.RunLimit > 0 {
		rules = append(rules, "run_limit "+strconv.Itoa(s.RunLimit))
	}
	if s.OnlyWhenIdle {
		rules = append(rules, "only_when_idle")
	}
	if s.OnlyWhenPluggedIn {
		rules = append(rules, "only_when_plugged_in")
	}
	for _, p := range s.NotWhileRunning {
		rules = append(rules, "not_while_running "+p)
	}
	if s.OnlyWhenOthersAreFull != "" && s.OnlyWhenOthersAreFull != helper.Never {
		rules = append(rules, "only_when_others_are_full "+string(s.OnlyWhenOthersAreFull))
	}
	if s.LowPriority != "" && s.LowPriority != helper.Never {
		rules = append(rules, "low_priority "+string(s.LowPriority))
	}
	return rules
}
