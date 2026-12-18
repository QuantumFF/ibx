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
