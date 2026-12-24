package availability_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/availability"
	"github.com/QuantumFF/ibx/internal/readings"
)

const (
	cores      = 8
	minute     = time.Minute
	supervisor = 500
)

type machine struct {
	t        *testing.T
	dir      string
	now      time.Time
	busy     time.Duration
	total    time.Duration
	runs     time.Duration
	programs []readings.Program
	details  map[int]readings.Detail
	power    readings.Power
}

func newMachine(t *testing.T) *machine {
	return &machine{t: t, dir: t.TempDir(), now: time.Date(2030, 1, 1, 9, 0, 0, 0, time.UTC), power: readings.Power{Plugged: true}}
}

func (m *machine) spend(d time.Duration, share, ibxShare float64) {
	m.now = m.now.Add(d)
	m.total += d * cores
	m.busy += time.Duration(float64(d*cores) * (share + ibxShare))
	m.runs += time.Duration(float64(d*cores) * ibxShare)
}

func (m *machine) read(listed ...string) availability.State {
	m.t.Helper()
	programs := append([]readings.Program{
		{PID: 1, PPID: 0, Name: "init"},
		{PID: supervisor, PPID: 1, Name: "ibx", CPU: time.Second},
		{PID: supervisor + 1, PPID: supervisor, Name: "go", CPU: m.runs},
	}, m.programs...)
	data, err := json.Marshal(map[string]any{
		"now":      m.now,
		"cpu":      readings.CPU{Cores: cores, Busy: m.busy, Total: m.total},
		"programs": programs,
		"details":  m.details,
		"power":    m.power,
	})
	if err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.dir, readings.OverrideFile), data, 0o600); err != nil {
		m.t.Fatal(err)
	}
	meter := availability.Meter{Source: readings.NewOverride(readings.NewSystem(), m.dir), History: filepath.Join(m.dir, "cpu-samples.json")}
	s, err := meter.Read([]int{supervisor}, listed)
	if err != nil {
		m.t.Fatal(err)
	}
	return s
}

func (m *machine) quietFor(minutes int, share, ibxShare float64) availability.State {
	m.t.Helper()
	s := m.read()
	for range minutes {
		m.spend(minute, share, ibxShare)
		s = m.read()
	}
	return s
}

func TestAMachineWithNoHistoryIsInUse(t *testing.T) {
	if s := newMachine(t).read(); !s.InUse {
		t.Error("a Machine read once counts as idle, want in use until it has 10 minutes of samples")
	}
}

func TestAMachineBelowTenPercentForTenMinutesIsIdle(t *testing.T) {
	m := newMachine(t)
	if s := m.quietFor(9, 0.05, 0); !s.InUse {
		t.Error("a Machine quiet for 9 minutes counts as idle, want in use until 10")
	}
	if s := m.quietFor(1, 0.05, 0); s.InUse {
		t.Error("a Machine at 5% CPU for 10 minutes counts as in use, want idle")
	}
}

func TestAMinuteOfWorkWithinTheTenMinutesMeansInUse(t *testing.T) {
	m := newMachine(t)
	m.quietFor(12, 0.05, 0)
	m.spend(minute, 0.5, 0)
	m.read()
	if s := m.quietFor(9, 0.05, 0); !s.InUse {
		t.Error("a Machine at 50% CPU 9 minutes ago counts as idle")
	}
	if s := m.quietFor(1, 0.05, 0); s.InUse {
		t.Error("a Machine quiet for 10 minutes since its last busy minute counts as in use")
	}
}

func TestIbxsOwnRunsDontCount(t *testing.T) {
	m := newMachine(t)
	if s := m.quietFor(11, 0.05, 0.9); s.InUse {
		t.Error("a Machine busy only with ibx's Runs counts as in use, want idle")
	}
}

func TestAGapInTheSamplesMeansInUse(t *testing.T) {
	m := newMachine(t)
	m.read()
	m.spend(11*minute, 0.01, 0)
	if s := m.read(); !s.InUse {
		t.Error("two samples 11 minutes apart count as idle, though anything may have happened between them")
	}
}

func TestListedProgramsOutsideIbxsRunsAreRunning(t *testing.T) {
	m := newMachine(t)
	m.programs = []readings.Program{
		{PID: 20, PPID: 1, Name: "steam"},
		{PID: 21, PPID: supervisor + 1, Name: "blender"},
		{PID: 22, PPID: 1, Name: "VeryLongGameNam"},
	}
	got := m.read("blender", "steam", "VeryLongGameName", "obs").Running
	if want := []string{"steam", "VeryLongGameName"}; !slices.Equal(got, want) {
		t.Errorf("Running = %q, want %q; a listed program in one of ibx's Runs doesn't count", got, want)
	}
}

func TestPowerIsRead(t *testing.T) {
	m := newMachine(t)
	m.power = readings.Power{Battery: true}
	if s := m.read(); s.Power != m.power {
		t.Errorf("Power = %+v, want %+v", s.Power, m.power)
	}
}

func in(thread string, args ...string) readings.Detail {
	return readings.Detail{Args: args, Dir: "/repo", Env: map[string]string{"T3CODE_THREAD_ID": thread}}
}

func TestLocalCommandsNameTheirSessionReasonAndUse(t *testing.T) {
	m := newMachine(t)
	started := m.now.Add(-minute)
	suite := in("one", "node", "/bin/pnpm", "test")
	suite.Env["IBX_LOCAL"] = "needs the phone"
	m.details = map[int]readings.Detail{
		20:  in("one", "claude"),
		21:  in("one", "/bin/bash", "-c", "eval 'pnpm test | tail'"),
		22:  suite,
		24:  in("one", "tail"),
		30:  in("two", "java", "org.gradle.GradleDaemon"),
		40:  in("one", "gopls"),
		50:  {Args: []string{"firefox"}},
		501: in("one", "go", "test"),
	}
	work := func(cpu time.Duration) []readings.Program {
		return []readings.Program{
			{PID: 20, PPID: 1, Name: "claude", CPU: time.Hour, Started: started},
			{PID: 21, PPID: 20, Name: "bash", Started: started},
			{PID: 22, PPID: 21, Name: "node", CPU: cpu / 4, Memory: 1 << 20, Started: started},
			{PID: 23, PPID: 22, Name: "chrome", CPU: 3 * cpu / 4, Memory: 2 << 20, Started: started},
			{PID: 24, PPID: 21, Name: "tail", Started: started},
			{PID: 30, PPID: 1, Name: "java", Memory: 2 << 30, Started: started},
			{PID: 40, PPID: 20, Name: "gopls", CPU: time.Second, Memory: 1 << 20, Started: started},
			{PID: 50, PPID: 1, Name: "firefox", CPU: time.Hour, Started: started},
		}
	}
	m.programs = work(2 * minute)
	got := m.read().Local
	want := []availability.LocalCommand{
		{PID: 21, Session: "t3code/one", Command: "pnpm test", Script: "eval 'pnpm test | tail'", Reason: "needs the phone", Dir: "/repo", Started: started, Cores: 2, Memory: 3 << 20},
		{PID: 30, Session: "t3code/two", Command: "java GradleDaemon", Dir: "/repo", Started: started, Memory: 2 << 30},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Local = %+v, want %+v", got, want)
	}

	m.spend(10*time.Second, 0.5, 0)
	m.programs = work(2*minute + 40*time.Second)
	if got := m.read().Local; len(got) != 2 || got[0].Cores != 4 {
		t.Errorf("10 seconds later Local = %+v, want 4 cores used since the last sample by the first", got)
	}
}

func (m *machine) onTwoCores(pid, ppid int, name string) readings.Program {
	return readings.Program{PID: pid, PPID: ppid, Name: name, CPU: 2 * minute, Started: m.now.Add(-minute)}
}

func (m *machine) waiting(pid, ppid int, name string) readings.Program {
	return readings.Program{PID: pid, PPID: ppid, Name: name, Started: m.now.Add(-minute)}
}

func TestASandboxAroundTheCommandIsSeenThrough(t *testing.T) {
	m := newMachine(t)
	tested := in("one", "go", "test", "./...")
	tested.Env["IBX_LOCAL"] = "needs the phone"
	m.details = map[int]readings.Detail{
		20: in("one", "codex", "app-server"),
		21: in("one", "codex-linux-sandbox", "--", "bash", "-lc", "go test ./..."),
		22: in("one", "bwrap", "--unshare-net", "bash", "-lc", "go test ./..."),
		23: in("one", "bash", "-lc", "go test ./..."),
		24: tested,
	}
	m.programs = []readings.Program{
		m.waiting(20, 1, "codex"),
		m.waiting(21, 20, "codex-linux-san"),
		m.waiting(22, 21, "bwrap"),
		m.waiting(23, 22, "bash"),
		m.onTwoCores(24, 23, "go"),
	}
	got := m.read().Local
	if len(got) != 1 || got[0].PID != 23 || got[0].Command != "go test ./..." || got[0].Script != "go test ./..." || got[0].Reason != "needs the phone" {
		t.Errorf("Local = %+v, want go test with its script and reason", got)
	}
}

func TestIbxSendingARunIsNoLocalCommand(t *testing.T) {
	m := newMachine(t)
	m.details = map[int]readings.Detail{
		20: in("one", "bash", "-c", "ibx run 'go test'"),
		21: in("one", "ibx", "run", "go test"),
		22: in("one", "rsync"),
		30: in("two", "ibx", "run", "make"),
		31: in("two", "bash", "-c", "make"),
		32: in("two", "make"),
	}
	m.programs = []readings.Program{
		m.waiting(20, 1, "bash"),
		m.waiting(21, 20, "ibx"),
		m.onTwoCores(22, 21, "rsync"),
		m.waiting(30, 1, "ibx"),
		m.waiting(31, 30, "bash"),
		m.onTwoCores(32, 31, "make"),
	}
	if got := m.read().Local; len(got) != 1 || got[0].Command != "make" {
		t.Errorf("Local = %+v, want only the command ibx ran here because its folder is outside git", got)
	}
}

func TestTheBusiestSessionComesFirstWithItsCommandsTogether(t *testing.T) {
	m := newMachine(t)
	m.details = map[int]readings.Detail{20: in("one", "a"), 21: in("two", "b"), 22: in("one", "c")}
	m.programs = []readings.Program{m.onTwoCores(20, 1, "a"), m.onTwoCores(21, 1, "b"), m.onTwoCores(22, 1, "c")}
	m.programs[1].CPU = 3 * minute
	var order []string
	for _, c := range m.read().Local {
		order = append(order, c.Command)
	}
	if want := []string{"a", "c", "b"}; !slices.Equal(order, want) {
		t.Errorf("Local lists %q, want %q", order, want)
	}
}

func TestABusyAgentStartedByACommandIsNamedItself(t *testing.T) {
	m := newMachine(t)
	m.details = map[int]readings.Detail{
		20: in("one", "bash", "-c", "claude -p review"),
		21: in("one", "claude", "-p", "review"),
		22: in("one", "node", "/opt/idle-server"),
	}
	m.programs = []readings.Program{m.waiting(20, 1, "bash"), m.onTwoCores(21, 20, "claude"), m.waiting(22, 21, "node")}
	if got := m.read().Local; len(got) != 1 || got[0].Command != "claude -p review" {
		t.Errorf("Local = %+v, want the agent, not its idle child", got)
	}
}

func TestAnAgentsFinishedCommandsDontHideTheOneGoing(t *testing.T) {
	m := newMachine(t)
	m.details = map[int]readings.Detail{
		20: in("one", "bash", "-c", "claude -p review"),
		21: in("one", "claude", "-p", "review"),
		22: in("one", "go", "test"),
	}
	agent := m.waiting(21, 20, "claude")
	agent.CPU, agent.Reaped = 11*minute, 10*minute
	m.programs = []readings.Program{m.waiting(20, 1, "bash"), agent, m.onTwoCores(22, 21, "go")}
	if got := m.read().Local; len(got) != 1 || got[0].Command != "go test" {
		t.Errorf("Local = %+v, want the command going now", got)
	}
}
