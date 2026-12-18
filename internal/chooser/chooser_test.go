package chooser_test

import (
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/chooser"
)

const gib = 1 << 30

func idle(name string) chooser.Machine {
	return chooser.Machine{Name: name, OS: "linux", Arch: "amd64", Cores: 8, MemoryTotal: 16 * gib, MemoryAvailable: 14 * gib, Mirror: chooser.MirrorCurrent}
}

func with(m chooser.Machine, change func(*chooser.Machine)) chooser.Machine {
	change(&m)
	return m
}

func TestChoose(t *testing.T) {
	tests := []struct {
		name     string
		needs    chooser.Needs
		machines []chooser.Machine
		want     string
		reason   []string
	}{
		{
			name:     "the only Machine",
			machines: []chooser.Machine{idle("a")},
			want:     "a",
			reason:   []string{"a is the only Machine in the Pool", "8 of 8 cores and 14 GiB of memory free"},
		},
		{
			name: "the Machine with the most free cores",
			machines: []chooser.Machine{
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 7 }),
				with(idle("free"), func(m *chooser.Machine) { m.Load = 1 }),
			},
			want:   "free",
			reason: []string{"free had the most free room, 7 of 8 cores", "busy had 1 of 8 cores"},
		},
		{
			name: "more cores on a bigger Machine count as more room",
			machines: []chooser.Machine{
				with(idle("small"), func(m *chooser.Machine) { m.Cores = 4 }),
				with(idle("big"), func(m *chooser.Machine) { m.Cores = 32; m.Load = 16 }),
			},
			want: "big",
		},
		{
			name: "a Machine that refused the Run is left out",
			machines: []chooser.Machine{
				with(idle("refusing"), func(m *chooser.Machine) { m.Refused = "it said no" }),
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 7 }),
			},
			want:   "busy",
			reason: []string{"refusing refused the Run: it said no"},
		},
		{
			name: "current Runs count when the load hasn't caught up",
			machines: []chooser.Machine{
				with(idle("running"), func(m *chooser.Machine) { m.Runs = 6 }),
				with(idle("quiet"), func(m *chooser.Machine) { m.Load = 3 }),
			},
			want: "quiet",
		},
		{
			name: "a Machine whose Setup Script failed is skipped",
			machines: []chooser.Machine{
				with(idle("broken"), func(m *chooser.Machine) { m.SetupFailed = "the Project's Setup Script failed there with exit code 3" }),
				with(idle("ready"), func(m *chooser.Machine) { m.Load = 6 }),
			},
			want:   "ready",
			reason: []string{"broken can't take this Project's Runs: the Project's Setup Script failed there with exit code 3"},
		},
		{
			name: "an up-to-date Mirror wins a close call",
			machines: []chooser.Machine{
				with(idle("roomier"), func(m *chooser.Machine) { m.Load = 1; m.Mirror = chooser.MirrorMissing }),
				with(idle("mirrored"), func(m *chooser.Machine) { m.Load = 1.5 }),
			},
			want:   "mirrored",
			reason: []string{"about as much free room as roomier", "up to date", "not there yet"},
		},
		{
			name: "a Mirror behind the Checkout beats a missing one in a close call",
			machines: []chooser.Machine{
				with(idle("missing"), func(m *chooser.Machine) { m.Mirror = chooser.MirrorMissing }),
				with(idle("behind"), func(m *chooser.Machine) { m.Load = 0.5; m.Mirror = chooser.MirrorBehind }),
			},
			want: "behind",
		},
		{
			name: "an up-to-date Mirror doesn't outweigh much more room",
			machines: []chooser.Machine{
				with(idle("mirrored"), func(m *chooser.Machine) { m.Load = 5 }),
				with(idle("roomier"), func(m *chooser.Machine) { m.Mirror = chooser.MirrorMissing }),
			},
			want: "roomier",
		},
		{
			name: "more free memory decides between equal Machines",
			machines: []chooser.Machine{
				with(idle("tight"), func(m *chooser.Machine) { m.MemoryAvailable = 2 * gib }),
				idle("spacious"),
			},
			want: "spacious",
		},
		{
			name:     "the first in the Pool wins a tie",
			machines: []chooser.Machine{idle("first"), idle("second")},
			want:     "first",
		},
		{
			name: "a Paused Machine is never chosen",
			machines: []chooser.Machine{
				with(idle("paused"), func(m *chooser.Machine) { m.Paused = true }),
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 8 }),
			},
			want:   "busy",
			reason: []string{"paused is Paused"},
		},
		{
			name: "a full Machine is never chosen",
			machines: []chooser.Machine{
				with(idle("full"), func(m *chooser.Machine) { m.RunLimit = 2; m.Runs = 2 }),
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 7 }),
			},
			want:   "busy",
			reason: []string{"full is full, with 2 Runs going and a limit of 2 Runs"},
		},
		{
			name: "a Machine below its Run limit can be chosen",
			machines: []chooser.Machine{
				with(idle("room"), func(m *chooser.Machine) { m.RunLimit = 2; m.Runs = 1 }),
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 7 }),
			},
			want: "room",
		},
		{
			name:  "a Machine with another processor type is never chosen",
			needs: chooser.Needs{OS: "linux", Arch: "arm64"},
			machines: []chooser.Machine{
				idle("intel"),
				with(idle("arm"), func(m *chooser.Machine) { m.Arch = "arm64"; m.Load = 7 }),
			},
			want:   "arm",
			reason: []string{"intel has an amd64 processor, and the Project needs arm64"},
		},
		{
			name:     "a Machine with another operating system is never chosen",
			needs:    chooser.Needs{OS: "linux"},
			machines: []chooser.Machine{with(idle("bsd"), func(m *chooser.Machine) { m.OS = "freebsd" })},
			reason:   []string{"bsd runs freebsd, and the Project needs linux"},
		},
		{
			name:  "a Machine without the memory the Run needs is never chosen",
			needs: chooser.Needs{Memory: 4 * gib},
			machines: []chooser.Machine{
				with(idle("low"), func(m *chooser.Machine) { m.MemoryAvailable = 3 * gib }),
				with(idle("enough"), func(m *chooser.Machine) { m.Load = 7 }),
			},
			want:   "enough",
			reason: []string{"low has 3 GiB of memory free, and the Run needs 4 GiB"},
		},
		{
			name: "an unreachable Machine is skipped",
			machines: []chooser.Machine{
				{Name: "gone", Unreachable: "no answer within 5s"},
				with(idle("here"), func(m *chooser.Machine) { m.Load = 7 }),
			},
			want:   "here",
			reason: []string{"gone is unreachable: no answer within 5s"},
		},
		{
			name: "a Machine that can't run ibx is skipped",
			machines: []chooser.Machine{
				{Name: "mac", Unsupported: "it runs Darwin"},
				with(idle("linux"), func(m *chooser.Machine) { m.Load = 7 }),
			},
			want:   "linux",
			reason: []string{"mac can't run ibx: it runs Darwin"},
		},
		{
			name: "wait when no Machine can take the Run",
			machines: []chooser.Machine{
				with(idle("paused"), func(m *chooser.Machine) { m.Paused = true }),
				with(idle("full"), func(m *chooser.Machine) { m.RunLimit = 1; m.Runs = 1 }),
			},
			reason: []string{"no Machine can take the Run now", "paused is Paused", "full is full"},
		},
		{
			name:   "wait with an empty Pool",
			reason: []string{"no Machines"},
		},
		{
			name:     "a fully loaded Machine still takes a Run when nothing stops it",
			machines: []chooser.Machine{with(idle("loaded"), func(m *chooser.Machine) { m.Load = 20 })},
			want:     "loaded",
			reason:   []string{"0 of 8 cores"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := chooser.Choose(tt.needs, tt.machines)
			if got.Machine != tt.want || got.Wait() != (tt.want == "") {
				t.Errorf("Choose chose %q with the reason %q, want %q", got.Machine, got.Reason, tt.want)
			}
			for _, part := range tt.reason {
				if !strings.Contains(got.Reason, part) {
					t.Errorf("the reason %q doesn't mention %q", got.Reason, part)
				}
			}
		})
	}
}
