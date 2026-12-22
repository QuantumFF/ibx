package chooser_test

import (
	"slices"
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
		full     []string
		giveUp   bool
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
			name: "without a known memory need a Run needs 1 GiB free",
			machines: []chooser.Machine{
				with(idle("tight"), func(m *chooser.Machine) { m.MemoryAvailable = 512 << 20 }),
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 7 }),
			},
			want:   "busy",
			reason: []string{"tight has 512 MiB of memory free, and the Run needs 1 GiB"},
		},
		{
			name: "without a known memory need a small Machine needs half its memory free",
			machines: []chooser.Machine{
				with(idle("small"), func(m *chooser.Machine) { m.MemoryTotal, m.MemoryAvailable = 1<<30, 600<<20 }),
			},
			want: "small",
		},
		{
			name:  "a short Run goes to a Machine with a Run for each core",
			needs: chooser.Needs{Short: true},
			machines: []chooser.Machine{
				with(idle("full"), func(m *chooser.Machine) { m.Runs = 8 }),
			},
			want: "full",
		},
		{
			name:  "a short Run stays within the Run limit",
			needs: chooser.Needs{Short: true},
			machines: []chooser.Machine{
				with(idle("limited"), func(m *chooser.Machine) { m.Runs, m.RunLimit = 2, 2 }),
			},
			reason: []string{"limited is full"},
			full:   []string{"limited"},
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
			name:  "a Run that needs Project Secrets goes only to an allowed Machine",
			needs: chooser.Needs{Permission: true},
			machines: []chooser.Machine{
				idle("rented"),
				with(idle("mine"), func(m *chooser.Machine) { m.Load = 6; m.Allowed = true }),
			},
			want:   "mine",
			reason: []string{"rented isn't allowed this Project's Withheld Files and Project Secrets", "ibx permission allow rented"},
		},
		{
			name:     "a Run that needs Project Secrets gives up when no Machine is allowed",
			needs:    chooser.Needs{Permission: true},
			machines: []chooser.Machine{idle("rented")},
			reason:   []string{"no Machine can take the Run now", "rented isn't allowed"},
			giveUp:   true,
		},
		{
			name:     "a Run that needs nothing secret goes to a Machine that isn't allowed",
			machines: []chooser.Machine{idle("rented")},
			want:     "rented",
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
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 7 }),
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
			giveUp:   true,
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
			full:   []string{"full"},
		},
		{
			name:   "give up with an empty Pool",
			reason: []string{"no Machines"},
			giveUp: true,
		},
		{
			name: "a Machine in use is never chosen under only_when_idle",
			machines: []chooser.Machine{
				with(idle("desk"), func(m *chooser.Machine) { m.OnlyWhenIdle = true; m.InUse = true }),
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 7 }),
			},
			want:   "busy",
			reason: []string{"desk is in use, and only_when_idle keeps Runs away until it has been idle for 10 minutes"},
		},
		{
			name: "an idle Machine is chosen under only_when_idle",
			machines: []chooser.Machine{
				with(idle("desk"), func(m *chooser.Machine) { m.OnlyWhenIdle = true }),
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 7 }),
			},
			want: "desk",
		},
		{
			name: "a Machine on battery is never chosen under only_when_plugged_in",
			machines: []chooser.Machine{
				with(idle("laptop"), func(m *chooser.Machine) { m.OnlyWhenPluggedIn = true; m.OnBattery = true }),
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 7 }),
			},
			want:   "busy",
			reason: []string{"laptop is on battery, and only_when_plugged_in keeps Runs away until it is plugged in"},
		},
		{
			name: "a Machine on battery is chosen without only_when_plugged_in",
			machines: []chooser.Machine{
				with(idle("laptop"), func(m *chooser.Machine) { m.OnBattery = true }),
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 7 }),
			},
			want: "laptop",
		},
		{
			name: "a Machine running a listed program is never chosen",
			machines: []chooser.Machine{
				with(idle("gaming"), func(m *chooser.Machine) { m.Running = []string{"steam", "cs2"} }),
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 7 }),
			},
			want:   "busy",
			reason: []string{"gaming is running steam and cs2, and not_while_running keeps Runs away while they run"},
		},
		{
			name: "a Machine that waits for the others to be full is passed over while another has room",
			machines: []chooser.Machine{
				with(idle("sender"), func(m *chooser.Machine) { m.OnlyWhenOthersAreFull = true }),
				with(idle("busy"), func(m *chooser.Machine) { m.Load = 6 }),
			},
			want:   "busy",
			reason: []string{"sender takes Runs only when the others are full (only_when_others_are_full)"},
		},
		{
			name: "a Machine that waits for the others to be full takes the Run once they are",
			machines: []chooser.Machine{
				with(idle("sender"), func(m *chooser.Machine) { m.OnlyWhenOthersAreFull = true }),
				with(idle("loaded"), func(m *chooser.Machine) { m.Load = 7.5 }),
				with(idle("limited"), func(m *chooser.Machine) { m.RunLimit = 1; m.Runs = 1 }),
			},
			want: "sender",
		},
		{
			name:  "past the wait limit, a full Machine that doesn't wait for the others wins a tie against one that does",
			needs: chooser.Needs{PastWaitLimit: true},
			machines: []chooser.Machine{
				with(idle("sender"), func(m *chooser.Machine) { m.OnlyWhenOthersAreFull = true; m.Load = 9 }),
				with(idle("loaded"), func(m *chooser.Machine) { m.Load = 9 }),
			},
			want: "loaded",
		},
		{
			name:  "past the wait limit, a full Machine that doesn't wait for the others wins a close call against one that does",
			needs: chooser.Needs{PastWaitLimit: true},
			machines: []chooser.Machine{
				with(idle("sender"), func(m *chooser.Machine) { m.OnlyWhenOthersAreFull = true; m.Load = 7.2 }),
				with(idle("loaded"), func(m *chooser.Machine) { m.Load = 7.5 }),
			},
			want:   "loaded",
			reason: []string{"loaded had about as much free room as sender", "sender takes Runs only when the others are full"},
		},
		{
			name:     "a Machine that waits for the others to be full takes the Run when it is alone",
			machines: []chooser.Machine{with(idle("sender"), func(m *chooser.Machine) { m.OnlyWhenOthersAreFull = true; m.Load = 2 })},
			want:     "sender",
		},
		{
			name:     "a Machine with a Run for each core is full",
			machines: []chooser.Machine{with(idle("loaded"), func(m *chooser.Machine) { m.Runs = 8 })},
			reason:   []string{"loaded is full, with 8 Runs going on 8 cores"},
			full:     []string{"loaded"},
		},
		{
			name:     "load doesn't make a Machine full",
			machines: []chooser.Machine{with(idle("gaming"), func(m *chooser.Machine) { m.Load = 20; m.Runs = 1 })},
			want:     "gaming",
			reason:   []string{"0 of 8 cores"},
		},
		{
			name:     "past the wait limit, a Machine with a Run for each core takes the Run",
			needs:    chooser.Needs{PastWaitLimit: true},
			machines: []chooser.Machine{with(idle("loaded"), func(m *chooser.Machine) { m.Load = 20; m.Runs = 8 })},
			want:     "loaded",
			reason:   []string{"0 of 8 cores"},
		},
		{
			name:  "past the wait limit, the least busy Machine takes the Run",
			needs: chooser.Needs{PastWaitLimit: true},
			machines: []chooser.Machine{
				with(idle("swamped"), func(m *chooser.Machine) { m.Runs = 8; m.Load = 30 }),
				with(idle("loaded"), func(m *chooser.Machine) { m.Runs = 8; m.Load = 12 }),
			},
			want: "loaded",
		},
		{
			name:  "past the wait limit, a Machine without the memory the Run needs is never chosen",
			needs: chooser.Needs{PastWaitLimit: true, Memory: 4 * gib},
			machines: []chooser.Machine{
				with(idle("low"), func(m *chooser.Machine) { m.Runs = 8; m.MemoryAvailable = 3 * gib }),
				with(idle("loaded"), func(m *chooser.Machine) { m.Runs = 8; m.Load = 30 }),
			},
			want: "loaded",
		},
		{
			name:  "past the wait limit, a Machine at its Run limit is never chosen",
			needs: chooser.Needs{PastWaitLimit: true},
			machines: []chooser.Machine{
				with(idle("limited"), func(m *chooser.Machine) { m.RunLimit = 1; m.Runs = 1 }),
			},
			reason: []string{"limited is full, with 1 Run going and a limit of 1 Run"},
			full:   []string{"limited"},
		},
		{
			name:  "past the wait limit, an Availability Rule still keeps the Run away",
			needs: chooser.Needs{PastWaitLimit: true},
			machines: []chooser.Machine{
				with(idle("desk"), func(m *chooser.Machine) { m.OnlyWhenIdle = true; m.InUse = true }),
			},
			reason: []string{"desk is in use"},
		},
		{
			name: "Runs waiting ahead in a Machine's Queue count towards its Run limit",
			machines: []chooser.Machine{
				with(idle("limited"), func(m *chooser.Machine) { m.RunLimit = 2; m.Runs = 1; m.Ahead = 1 }),
			},
			reason: []string{"limited is full, with 1 Run going and 1 waiting ahead in its Queue, and a limit of 2 Runs"},
			full:   []string{"limited"},
		},
		{
			name: "Runs waiting ahead in a Machine's Queue take its free cores",
			machines: []chooser.Machine{
				with(idle("queued"), func(m *chooser.Machine) { m.Runs = 2; m.Ahead = 6 }),
				with(idle("other"), func(m *chooser.Machine) { m.Load = 7.5; m.Runs = 8 }),
			},
			reason: []string{"queued is full", "other is full"},
			full:   []string{"queued", "other"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := chooser.Choose(tt.needs, tt.machines)
			if got.Machine != tt.want || got.Wait() != (tt.want == "") {
				t.Errorf("Choose chose %q with the reason %q, want %q", got.Machine, got.Reason, tt.want)
			}
			if !slices.Equal(got.Full, tt.full) {
				t.Errorf("Choose found %v full, want %v", got.Full, tt.full)
			}
			if got.GiveUp != tt.giveUp {
				t.Errorf("Choose said giving up is %v with the reason %q, want %v", got.GiveUp, got.Reason, tt.giveUp)
			}
			for _, part := range tt.reason {
				if !strings.Contains(got.Reason, part) {
					t.Errorf("the reason %q doesn't mention %q", got.Reason, part)
				}
			}
		})
	}
}

func TestChooseGivesUpOnlyWhenWaitingCannotHelp(t *testing.T) {
	tests := []struct {
		name    string
		needs   chooser.Needs
		machine chooser.Machine
		giveUp  bool
	}{
		{name: "unreachable", machine: chooser.Machine{Name: "gone", Unreachable: "no answer"}, giveUp: true},
		{name: "can't run ibx", machine: chooser.Machine{Name: "mac", Unsupported: "it runs Darwin"}, giveUp: true},
		{name: "Paused", machine: with(idle("paused"), func(m *chooser.Machine) { m.Paused = true }), giveUp: true},
		{name: "a failed Setup Script", machine: with(idle("broken"), func(m *chooser.Machine) { m.SetupFailed = "exit code 3" }), giveUp: true},
		{name: "less memory in all than the Run needs", needs: chooser.Needs{Memory: 32 * gib}, machine: idle("small"), giveUp: true},
		{name: "memory in use", needs: chooser.Needs{Memory: 15 * gib}, machine: idle("busy")},
		{name: "an Availability Rule", machine: with(idle("desk"), func(m *chooser.Machine) { m.OnlyWhenIdle = true; m.InUse = true })},
		{name: "a refusal", machine: with(idle("refusing"), func(m *chooser.Machine) { m.Refused = "it took another Run" })},
		{name: "full", machine: with(idle("full"), func(m *chooser.Machine) { m.Runs = 8 })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := chooser.Choose(tt.needs, []chooser.Machine{tt.machine})
			if !got.Wait() || got.GiveUp != tt.giveUp {
				t.Errorf("Choose chose %q and gave up %v with the reason %q, want no Machine and giving up %v", got.Machine, got.GiveUp, got.Reason, tt.giveUp)
			}
		})
	}
}

func TestTheSenderInUseTakesRunsOnlyWhileNoOtherMachineIsReachable(t *testing.T) {
	still := chooser.Needs{OthersStillUnreachable: true}
	inUse := with(idle("desk"), func(m *chooser.Machine) { m.Here = true; m.OnlyWhenIdle = true; m.InUse = true })
	gone := chooser.Machine{Name: "gone", Unreachable: "no answer"}
	tests := []struct {
		name     string
		needs    chooser.Needs
		machines []chooser.Machine
		want     string
		others   bool
	}{
		{name: "still unreachable when asked again", needs: still, machines: []chooser.Machine{gone, inUse}, want: "desk", others: true},
		{name: "unreachable once", machines: []chooser.Machine{gone, inUse}, others: true},
		{name: "another Machine is reachable but full", needs: still, machines: []chooser.Machine{gone, with(idle("full"), func(m *chooser.Machine) { m.Runs = 8 }), inUse}},
		{name: "another Machine is reachable but Paused", needs: still, machines: []chooser.Machine{with(idle("paused"), func(m *chooser.Machine) { m.Paused = true }), inUse}},
		{name: "the Run just moved off another Machine, which is reachable", needs: still, machines: []chooser.Machine{gone, {Name: "given-back", GivenBack: "steam started there"}, inUse}},
		{name: "the Sender is alone in the Pool", needs: still, machines: []chooser.Machine{inUse}},
		{name: "the rule is on another Machine", needs: still, machines: []chooser.Machine{gone, with(inUse, func(m *chooser.Machine) { m.Here = false })}},
		{name: "the Sender is Paused", needs: still, machines: []chooser.Machine{gone, with(inUse, func(m *chooser.Machine) { m.Paused = true })}, others: true},
		{name: "the Sender is at its Run limit", needs: still, machines: []chooser.Machine{gone, with(inUse, func(m *chooser.Machine) { m.RunLimit = 1; m.Runs = 1 })}, others: true},
		{name: "the Sender is on battery", needs: still, machines: []chooser.Machine{gone, with(inUse, func(m *chooser.Machine) { m.OnlyWhenPluggedIn = true; m.OnBattery = true })}, others: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := chooser.Choose(tt.needs, tt.machines)
			if got.Machine != tt.want || got.OthersUnreachable != tt.others {
				t.Errorf("Choose chose %q with the others unreachable %v and the reason %q, want %q and %v", got.Machine, got.OthersUnreachable, got.Reason, tt.want, tt.others)
			}
			if tt.want != "" && (!strings.Contains(got.Reason, "only_when_idle") || !strings.Contains(got.Reason, "gone is unreachable")) {
				t.Errorf("the reason %q doesn't say that only_when_idle was set aside because gone is unreachable", got.Reason)
			}
		})
	}
}

func TestAvailability(t *testing.T) {
	tests := []struct {
		name    string
		machine chooser.Machine
		want    string
	}{
		{"an idle Machine", idle("a"), "a can take Runs, with 8 of 8 cores and 14 GiB of memory free"},
		{"a Paused Machine", with(idle("a"), func(m *chooser.Machine) { m.Paused = true }), "a is Paused"},
		{"an unreachable Machine", with(idle("a"), func(m *chooser.Machine) { m.Unreachable = "ssh: timed out" }), "a is unreachable: ssh: timed out"},
		{"a full Machine", with(idle("a"), func(m *chooser.Machine) { m.Runs = 8 }), "a is full, with 8 Runs going on 8 cores"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := chooser.Availability(tt.machine); got != tt.want {
				t.Errorf("Availability() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRoomOn(t *testing.T) {
	tests := []struct {
		name    string
		machine chooser.Machine
		want    chooser.Room
	}{
		{"an idle Machine", idle("a"), chooser.RoomFree},
		{"a full Machine", with(idle("a"), func(m *chooser.Machine) { m.Runs = 8 }), chooser.RoomFull},
		{"a Machine at its Run limit", with(idle("a"), func(m *chooser.Machine) { m.RunLimit, m.Runs = 1, 1 }), chooser.RoomFull},
		{"a Machine in use", with(idle("a"), func(m *chooser.Machine) { m.OnlyWhenIdle, m.InUse = true, true }), chooser.RoomLater},
		{"a Paused Machine", with(idle("a"), func(m *chooser.Machine) { m.Paused = true }), chooser.RoomNone},
		{"an unreachable Machine", with(idle("a"), func(m *chooser.Machine) { m.Unreachable = "ssh: timed out" }), chooser.RoomNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := chooser.RoomOn(tt.machine); got != tt.want {
				t.Errorf("RoomOn() = %q, want %q", got, tt.want)
			}
		})
	}
}
