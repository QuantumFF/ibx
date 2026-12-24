package availability

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/commandline"
	"github.com/QuantumFF/ibx/internal/readings"
	"github.com/QuantumFF/ibx/internal/routing"
	"github.com/QuantumFF/ibx/internal/session"
)

const (
	leastCores    = 0.2
	leastMemory   = 1 << 30
	leastInterval = 5 * time.Second
	leastLifetime = time.Second
)

const ibxName = "ibx"

func carriesCommands(name string) bool {
	return name == "claude" || name == "agy" || name == "bwrap" || strings.HasPrefix(name, "codex")
}

type LocalCommand struct {
	PID     int       `json:"pid"`
	Session string    `json:"session"`
	Command string    `json:"command"`
	Script  string    `json:"script,omitempty"`
	Reason  string    `json:"reason,omitempty"`
	Dir     string    `json:"dir,omitempty"`
	Started time.Time `json:"started,omitzero"`
	Cores   float64   `json:"cores"`
	Memory  uint64    `json:"memory"`
}

type localWork struct {
	source   readings.Source
	programs map[int]readings.Program
	children map[int][]int
	runs     map[int]int
	details  map[int]readings.Detail
	sessions map[int]string
	roots    map[int]int
}

func findLocalWork(source readings.Source, programs []readings.Program, runs map[int]int) *localWork {
	w := &localWork{
		source: source, runs: runs,
		programs: map[int]readings.Program{}, children: map[int][]int{},
		details: map[int]readings.Detail{}, sessions: map[int]string{}, roots: map[int]int{},
	}
	for _, p := range programs {
		w.programs[p.PID] = p
	}
	for _, p := range programs {
		if root := w.root(p.PID); root != 0 && root != p.PID {
			w.children[p.PPID] = append(w.children[p.PPID], p.PID)
		}
	}
	return w
}

func (w *localWork) detail(pid int) readings.Detail {
	d, read := w.details[pid]
	if !read {
		d = w.source.Detail(pid, append(session.Variables(), routing.KeepLocalVariable)...)
		w.details[pid] = d
	}
	return d
}

func (w *localWork) session(pid int) string {
	if s, known := w.sessions[pid]; known {
		return s
	}
	w.sessions[pid] = ""
	p, alive := w.programs[pid]
	if _, ours := w.runs[pid]; ours || !alive {
		return ""
	}
	env := w.detail(pid).Env
	s := session.Of(func(name string) string { return env[name] })
	if s == "" {
		s = w.session(p.PPID)
	}
	w.sessions[pid] = s
	return s
}

func (w *localWork) root(pid int) int {
	if r, known := w.roots[pid]; known {
		return r
	}
	w.roots[pid] = 0
	s := w.session(pid)
	if s == "" {
		return 0
	}
	p, r := w.programs[pid], 0
	if w.session(p.PPID) == s {
		r = w.root(p.PPID)
	}
	if r == 0 && !carriesCommands(p.Name) {
		r = pid
	}
	w.roots[pid] = r
	return r
}

func (w *localWork) spent() map[int]time.Duration {
	spent := map[int]time.Duration{}
	for pid, p := range w.programs {
		if root := w.root(pid); root != 0 {
			spent[root] += p.CPU
		}
	}
	return spent
}

func (w *localWork) commands(now time.Time, spent map[int]time.Duration, before Sample) []LocalCommand {
	memory := map[int]uint64{}
	for pid, p := range w.programs {
		memory[w.root(pid)] += p.Memory
	}
	var found []LocalCommand
	for root, cpu := range spent {
		p := w.programs[root]
		c := LocalCommand{PID: root, Session: w.session(root), Started: p.Started, Cores: coresUsed(root, p, cpu, now, before), Memory: memory[root]}
		if c.Cores < leastCores && c.Memory < leastMemory {
			continue
		}
		c.Script, _ = commandline.ShellScript(w.detail(root).Args)
		said := w.telling(root)
		if w.programs[said].Name == ibxName {
			continue
		}
		d := w.detail(said)
		c.Command, c.Dir, c.Reason = commandline.FromArgs(d.Args), d.Dir, d.Env[routing.KeepLocalVariable]
		if script, given := commandline.ShellScript(d.Args); given {
			c.Command = script
		}
		c.Command = cmp.Or(c.Command, w.programs[said].Name)
		found = append(found, c)
	}
	total := map[string]float64{}
	for _, c := range found {
		total[c.Session] += c.Cores
	}
	slices.SortFunc(found, func(a, b LocalCommand) int {
		return cmp.Or(cmp.Compare(total[b.Session], total[a.Session]), cmp.Compare(a.Session, b.Session),
			cmp.Compare(b.Cores, a.Cores), cmp.Compare(b.Memory, a.Memory), cmp.Compare(a.PID, b.PID))
	})
	return found
}

func coresUsed(root int, p readings.Program, cpu time.Duration, now time.Time, before Sample) float64 {
	since := p.Started
	if earlier, sampled := before.Local[root]; sampled {
		cpu, since = max(0, cpu-earlier), before.At
	}
	if since.IsZero() {
		return 0
	}
	return float64(cpu) / float64(max(leastLifetime, now.Sub(since)))
}

func (w *localWork) telling(pid int) int {
	for {
		below := w.children[pid]
		switch name := w.programs[pid].Name; {
		case name == ibxName:
			below = slices.DeleteFunc(slices.Clone(below), func(child int) bool { return !commandline.IsShell(w.detail(child).Args) })
		case !carriesCommands(name) && !commandline.IsShell(w.detail(pid).Args):
			return pid
		}
		if len(below) == 0 {
			return pid
		}
		busiest := slices.MaxFunc(below, func(a, b int) int {
			return cmp.Or(cmp.Compare(w.treeCPU(a), w.treeCPU(b)), cmp.Compare(b, a))
		})
		if p := w.programs[pid]; carriesCommands(p.Name) && p.CPU-p.Reaped > w.treeCPU(busiest) {
			return pid
		}
		pid = busiest
	}
}

func (w *localWork) treeCPU(pid int) time.Duration {
	total := w.programs[pid].CPU
	for _, child := range w.children[pid] {
		total += w.treeCPU(child)
	}
	return total
}

func lastBefore(history []Sample, now time.Time) int {
	last := -1
	for i, s := range history {
		if !s.At.After(now.Add(-leastInterval)) {
			last = i
		}
	}
	return last
}

func comparedWith(history []Sample, now time.Time) Sample {
	if i := lastBefore(history, now); i >= 0 && now.Sub(history[i].At) <= longestGap {
		return history[i]
	}
	return Sample{}
}
