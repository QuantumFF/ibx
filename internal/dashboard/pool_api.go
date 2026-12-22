package dashboard

import (
	"net/url"
	"time"

	"github.com/QuantumFF/ibx/internal/commandline"
	"github.com/QuantumFF/ibx/internal/dashboard/api"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/session"
)

func (s *Server) stats(q url.Values) (any, error) {
	entries, err := s.ops.Log(runlog.Filter{})
	if err != nil {
		return nil, err
	}
	p := periodNamed(q.Get("period"))
	return statsJSON(p, gather(entries, p, time.Now())), nil
}

func ms(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}

func periodJSON(p period) api.Period {
	return api.Period{Name: p.Name, Label: p.Label, Every: p.Every}
}

func statsJSON(p period, st stats) api.Stats {
	t := st.Totals
	v := api.Stats{
		Period: periodJSON(p),
		Totals: api.Totals{
			Runs: t.Runs, Change: t.Change(), Succeeded: t.Succeeded(), SuccessRate: t.SuccessRate(), Failed: t.Failed, Broke: t.Broke, Lost: t.Lost, KeptHere: t.KeptHere,
			MedianMs: ms(t.Median), SlowestMs: ms(t.Slowest), P95Ms: ms(t.P95), SpentMs: ms(t.Spent), Timed: t.Timed, OverheadShare: t.OverheadShare(), OverheadEachMs: ms(t.OverheadEach()), WaitedMs: ms(t.Waited),
		},
		Activity:  api.Activity{Every: st.Activity.Every, Since: st.Activity.Since, Busiest: st.Activity.Busiest, Columns: make([]api.Column, len(st.Activity.Columns))},
		ByMachine: sharesJSON(st.ByMachine),
		ByProject: sharesJSON(st.ByProject),
		ByAgent:   sharesJSON(st.ByAgent),
		Commands:  sharesJSON(st.Commands),
		Kept:      sharesJSON(st.Kept),
		Durations: make([]api.Band, len(st.Durations)),
		Phases:    make([]api.Phase, len(st.Phases)),
		Recent:    loggedJSON(st.Recent),
		Failures:  loggedJSON(st.Failures),
	}
	for _, each := range periods {
		v.Periods = append(v.Periods, periodJSON(each))
	}
	for i, c := range st.Activity.Columns {
		v.Activity.Columns[i] = api.Column{Start: c.Start, Succeeded: c.Succeeded, Failed: c.Failed, KeptHere: c.KeptHere, MedianMs: ms(c.Median), P95Ms: ms(c.P95), BusyMs: map[string]float64{}}
		for name, busy := range c.Busy {
			v.Activity.Columns[i].BusyMs[name] = ms(busy)
		}
	}
	for i, b := range st.Durations {
		v.Durations[i] = api.Band{Label: b.Label, Succeeded: b.Succeeded, Failed: b.Failed}
	}
	for i, ph := range st.Phases {
		v.Phases[i] = api.Phase{Name: ph.Name, Tone: ph.Tone, TookMs: ms(ph.Took), Percent: ph.Percent}
	}
	return v
}

func sharesJSON(shares []share) []api.Share {
	all := make([]api.Share, len(shares))
	for i, s := range shares {
		all[i] = api.Share{Name: s.Name, Runs: s.Runs, Failed: s.Failed, FailedPercent: s.FailedPercent(), Percent: s.Percent, MedianMs: ms(s.Median), SpentMs: ms(s.Spent), Last: s.Last}
	}
	return all
}

func loggedJSON(runs []loggedRun) []api.LoggedRun {
	all := make([]api.LoggedRun, len(runs))
	for i, r := range runs {
		e := r.Entry
		all[i] = api.LoggedRun{
			Run: e.Run, Kind: string(e.Kind), Start: e.Start, TookMs: ms(e.Duration()), Command: e.Command, Title: commandline.Title(e.Command), Checkout: e.Checkout, Project: e.Project,
			Agent: e.Agent, Session: session.Name(e.Session), Sender: e.Sender, Machine: e.Machine, Reason: e.Reason, Error: e.Error, ExitCode: e.ExitCode, Outcome: string(r.Outcome),
			PeakMemory: e.Memory, Rejoined: e.Rejoined, Lost: e.Lost, Moved: e.Moved, Repeats: e.Repeats, Segments: make([]api.Segment, len(r.Segments)),
		}
		for j, seg := range r.Segments {
			all[i].Segments[j] = api.Segment{Name: seg.Name, Tone: seg.Tone, TookMs: ms(seg.Took), At: seg.at, Width: seg.width}
		}
	}
	return all
}

func (s *Server) pool(url.Values) (any, error) {
	machines, err := s.ops.Machines()
	if err != nil {
		return nil, err
	}
	v := api.Pool{Machines: make([]api.Machine, len(machines))}
	queued, err := s.ops.Queue()
	v.Queue = queuedJSON(queued)
	if err != nil {
		v.QueueError = err.Error()
	}
	if waiting, err := s.ops.Approvals(); err != nil {
		v.ApprovalsError = err.Error()
	} else {
		v.Approvals = len(waiting)
	}
	view := poolView{Queue: queued}
	for i, m := range machines {
		card := machineCard{MachineStatus: m}
		view.Machines = append(view.Machines, card)
		v.Machines[i] = machineJSON(card)
	}
	v.Going, v.Busy, v.Reached, v.Taking, v.Paused = view.Going(), view.Busy(), view.Reached(), view.Taking(), view.Paused()
	v.FreeCores, v.AllCores, v.Waiting = view.FreeCores(), view.AllCores(), view.Waiting()
	if oldest := view.Oldest(); !oldest.IsZero() {
		v.Oldest = &oldest
	}
	return v, nil
}

func machineJSON(m machineCard) api.Machine {
	b := m.Badge()
	v := api.Machine{Name: m.Name, Sender: m.Sender, Reached: m.Reached, State: m.State, Load: m.Load(), Badge: api.Badge{Label: b.Label, Tone: b.Tone}, Current: []api.CurrentRun{}, Local: []api.LocalCommand{}}
	for _, r := range m.Current() {
		v.Current = append(v.Current, api.CurrentRun{Run: r.Run, Command: r.Command, Title: commandline.Title(r.Command), Checkout: r.Dir, Started: r.Started, From: r.From, Reason: r.Reason, SetupFor: r.SetupFor})
	}
	for _, c := range m.Local() {
		v.Local = append(v.Local, api.LocalCommand{PID: c.PID, Title: commandline.Title(c.Command), Session: c.Session, SessionName: session.Name(c.Session), Reason: c.Reason, Dir: c.Dir, Started: c.Started, Cores: c.Cores, Memory: c.Memory})
	}
	if r := m.Report; r != nil {
		v.Report = &api.Readings{
			OS: r.OS, Arch: r.Arch, Cores: r.Cores, Load: r.Load, LoadPercent: m.LoadPercent(),
			MemoryUsed: m.MemoryUsed(), MemoryTotal: r.Memory.Total, MemoryPercent: m.MemoryPercent(),
			Going: m.Going(), Slots: m.Slots(), RunLimit: r.Settings.RunLimit, SlotsPercent: m.SlotsPercent(),
			Battery: r.Power.Battery, Plugged: r.Power.Plugged, InUse: r.InUse, Paused: r.Settings.Paused,
			Rules: append([]string{}, m.Rules()...), Running: append([]string{}, r.Running...),
			DiskUsed: r.Disk.Total - min(r.Disk.Free, r.Disk.Total), DiskFree: r.Disk.Free, DiskTotal: r.Disk.Total, DiskPercent: percent(int((r.Disk.Total-min(r.Disk.Free, r.Disk.Total))>>20), int(r.Disk.Total>>20)),
			Mirrors: make([]api.Mirror, len(r.Mirrors)),
		}
		for i, held := range r.Mirrors {
			v.Report.Mirrors[i] = api.Mirror{Checkout: held.Mirror, LastUsed: held.LastUsed}
		}
	}
	return v
}
