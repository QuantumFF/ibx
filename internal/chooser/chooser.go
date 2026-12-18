package chooser

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type Mirror int

const (
	MirrorMissing Mirror = iota
	MirrorBehind
	MirrorCurrent
)

func (m Mirror) String() string {
	switch m {
	case MirrorCurrent:
		return "up to date"
	case MirrorBehind:
		return "behind the Checkout"
	}
	return "not there yet"
}

type Needs struct {
	OS         string
	Arch       string
	Memory     uint64
	Permission bool
}

type Machine struct {
	Name            string
	Unreachable     string
	Unsupported     string
	Refused         string
	OS              string
	Arch            string
	Cores           int
	Load            float64
	MemoryTotal     uint64
	MemoryAvailable uint64
	Runs            int
	Paused          bool
	RunLimit        int
	Mirror          Mirror
	SetupFailed     string
	Allowed         bool

	InUse                 bool
	OnBattery             bool
	Running               []string
	OnlyWhenIdle          bool
	OnlyWhenPluggedIn     bool
	OnlyWhenOthersAreFull bool
}

type Choice struct {
	Machine string
	Reason  string
}

func (c Choice) Wait() bool {
	return c.Machine == ""
}

type candidate struct {
	Machine
	free float64
}

func Choose(needs Needs, machines []Machine) Choice {
	var candidates []candidate
	var skipped []string
	for _, m := range machines {
		if why := excluded(needs, m); why != "" {
			skipped = append(skipped, m.Name+" "+why)
			continue
		}
		candidates = append(candidates, candidate{Machine: m, free: freeCores(m)})
	}
	if slices.ContainsFunc(candidates, func(c candidate) bool { return !c.OnlyWhenOthersAreFull && c.free >= 1 }) {
		candidates = slices.DeleteFunc(candidates, func(c candidate) bool {
			if c.OnlyWhenOthersAreFull {
				skipped = append(skipped, c.Name+" takes Runs only when the others are full (only_when_others_are_full)")
			}
			return c.OnlyWhenOthersAreFull
		})
	}
	if len(candidates) == 0 {
		if len(skipped) == 0 {
			return Choice{Reason: "the Pool has no Machines"}
		}
		return Choice{Reason: "no Machine can take the Run now: " + strings.Join(skipped, "; ")}
	}
	roomiest := slices.MaxFunc(candidates, func(a, b candidate) int { return cmp.Compare(a.free, b.free) })
	margin := max(1, roomiest.free/10)
	near := slices.DeleteFunc(slices.Clone(candidates), func(c candidate) bool { return roomiest.free-c.free > margin })
	chosen := slices.MinFunc(near, func(a, b candidate) int {
		return cmp.Or(
			compareBool(a.OnlyWhenOthersAreFull, b.OnlyWhenOthersAreFull),
			cmp.Compare(b.Mirror, a.Mirror),
			cmp.Compare(b.free, a.free),
			cmp.Compare(b.MemoryAvailable, a.MemoryAvailable),
		)
	})
	var reason string
	switch {
	case len(machines) == 1:
		reason = chosen.Name + " is the only Machine in the Pool, with " + room(chosen)
	case chosen.free < roomiest.free && roomiest.OnlyWhenOthersAreFull:
		reason = fmt.Sprintf("%s had about as much free room as %s, %s, and %s takes Runs only when the others are full (only_when_others_are_full)",
			chosen.Name, roomiest.Name, room(chosen), roomiest.Name)
	case chosen.free < roomiest.free:
		reason = fmt.Sprintf("%s had about as much free room as %s, %s, and its Mirror is %s while %s's is %s",
			chosen.Name, roomiest.Name, room(chosen), chosen.Mirror, roomiest.Name, roomiest.Mirror)
	default:
		reason = chosen.Name + " had the most free room, " + room(chosen)
	}
	var others []string
	for _, c := range candidates {
		if c.Name != chosen.Name {
			others = append(others, c.Name+" had "+room(c))
		}
	}
	if others = append(others, skipped...); len(others) > 0 {
		reason += "; " + strings.Join(others, "; ")
	}
	return Choice{Machine: chosen.Name, Reason: reason}
}

func excluded(needs Needs, m Machine) string {
	switch {
	case m.Unreachable != "":
		return "is unreachable: " + m.Unreachable
	case m.Unsupported != "":
		return "can't run ibx: " + m.Unsupported
	case m.Refused != "":
		return "refused the Run: " + m.Refused
	case needs.Permission && !m.Allowed:
		return fmt.Sprintf("isn't allowed this Project's Withheld Files and Project Secrets, which the command needs; a person allows them with `ibx permission allow %s` in a terminal inside the Checkout", m.Name)
	case needs.OS != "" && m.OS != needs.OS:
		return fmt.Sprintf("runs %s, and the Project needs %s", m.OS, needs.OS)
	case needs.Arch != "" && m.Arch != needs.Arch:
		return fmt.Sprintf("has an %s processor, and the Project needs %s", m.Arch, needs.Arch)
	case m.SetupFailed != "":
		return "can't take this Project's Runs: " + m.SetupFailed
	case m.Paused:
		return "is Paused"
	case m.OnlyWhenIdle && m.InUse:
		return "is in use, and only_when_idle keeps Runs away until it has been idle for 10 minutes"
	case m.OnlyWhenPluggedIn && m.OnBattery:
		return "is on battery, and only_when_plugged_in keeps Runs away until it is plugged in"
	case len(m.Running) == 1:
		return "is running " + m.Running[0] + ", and not_while_running keeps Runs away while it runs"
	case len(m.Running) > 1:
		return "is running " + strings.Join(m.Running[:len(m.Running)-1], ", ") + " and " + m.Running[len(m.Running)-1] +
			", and not_while_running keeps Runs away while they run"
	case m.RunLimit > 0 && m.Runs >= m.RunLimit:
		return fmt.Sprintf("is full, with %s going and a limit of %s", runs(m.Runs), runs(m.RunLimit))
	case m.MemoryAvailable < needs.Memory:
		return fmt.Sprintf("has %s of memory free, and the Run needs %s", gib(m.MemoryAvailable), gib(needs.Memory))
	}
	return ""
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func freeCores(m Machine) float64 {
	return max(0, float64(m.Cores)-max(m.Load, float64(m.Runs)))
}

func room(c candidate) string {
	return fmt.Sprintf("%s of %d cores and %s of memory free", number(c.free), c.Cores, gib(c.MemoryAvailable))
}

func number(f float64) string {
	return strconv.FormatFloat(float64(int64(f*10+0.5))/10, 'f', -1, 64)
}

func gib(bytes uint64) string {
	return number(float64(bytes)/(1<<30)) + " GiB"
}

func runs(n int) string {
	if n == 1 {
		return "1 Run"
	}
	return strconv.Itoa(n) + " Runs"
}
