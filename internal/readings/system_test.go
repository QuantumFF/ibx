package readings_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/readings"
)

func TestSystemReadsThisLinuxComputer(t *testing.T) {
	s := readings.NewSystem()
	if d, err := s.Disk(t.TempDir()); err != nil || d.Total == 0 || d.Free > d.Total {
		t.Errorf("Disk: %+v, %v", d, err)
	}
	if m, err := s.Memory(); err != nil || m.Total == 0 || m.Available > m.Total {
		t.Errorf("Memory: %+v, %v", m, err)
	}
	if c, err := s.CPU(); err != nil || c.Cores == 0 || c.Total == 0 || c.Busy > c.Total {
		t.Errorf("CPU: %+v, %v", c, err)
	}
	if l, err := s.Load(); err != nil || l.Average < 0 {
		t.Errorf("Load: %+v, %v", l, err)
	}
	programs, err := s.Programs()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range programs {
		if p.PID == os.Getpid() {
			found = true
			if p.PPID != os.Getppid() || p.Name == "" {
				t.Errorf("this test reads as %+v, want parent %d and a name", p, os.Getppid())
			}
		}
	}
	if !found {
		t.Errorf("Programs has no entry for this test, PID %d", os.Getpid())
	}
}

func supplies(t *testing.T, sys string, supplies map[string]map[string]string) {
	t.Helper()
	for name, files := range supplies {
		for file, content := range files {
			path := filepath.Join(sys, "class", "power_supply", name, file)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestPower(t *testing.T) {
	cases := []struct {
		name     string
		supplies map[string]map[string]string
		want     readings.Power
	}{
		{"a desktop has no battery and counts as plugged in", nil, readings.Power{Plugged: true}},
		{"a laptop on mains", map[string]map[string]string{
			"AC":   {"type": "Mains", "online": "1"},
			"BAT0": {"type": "Battery", "status": "Charging"},
		}, readings.Power{Battery: true, Plugged: true}},
		{"a laptop off mains", map[string]map[string]string{
			"ACAD": {"type": "Mains", "online": "0"},
			"BAT1": {"type": "Battery", "status": "Discharging"},
		}, readings.Power{Battery: true, Plugged: false}},
		{"a battery with no mains entry goes by its status", map[string]map[string]string{
			"BAT0": {"type": "Battery", "status": "Discharging"},
		}, readings.Power{Battery: true, Plugged: false}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sys := t.TempDir()
			supplies(t, sys, c.supplies)
			got, err := readings.System{Proc: "/proc", Sys: sys}.Power()
			if err != nil || got != c.want {
				t.Errorf("Power() = %+v, %v; want %+v", got, err, c.want)
			}
		})
	}
}

func TestLoadIsTheOneMinuteAverage(t *testing.T) {
	proc := t.TempDir()
	if err := os.WriteFile(filepath.Join(proc, "loadavg"), []byte("3.25 2.10 1.00 4/812 12345\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readings.System{Proc: proc}.Load()
	if err != nil || got.Average != 3.25 {
		t.Errorf("Load() = %+v, %v; want an average of 3.25", got, err)
	}
}

func TestProgramsReadNameParentAndCPUTimeFromStat(t *testing.T) {
	proc := t.TempDir()
	dir := filepath.Join(proc, "42")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proc, "stat"), []byte("cpu 1 2 3 4\nbtime 1700000000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stat := "42 (Web Content) S 7 42 42 0 -1 4194560 100 0 0 0 150 50 30 20 20 0 1 0 250 0 3 0\n"
	if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o644); err != nil {
		t.Fatal(err)
	}
	programs, err := readings.System{Proc: proc}.Programs()
	want := readings.Program{PID: 42, PPID: 7, Name: "Web Content", CPU: 2500 * time.Millisecond, Reaped: 500 * time.Millisecond, Memory: 3 * uint64(os.Getpagesize()), Started: time.Unix(1700000002, 5e8)}
	if err != nil || len(programs) != 1 || programs[0] != want {
		t.Errorf("Programs() = %+v, %v; want %+v", programs, err, want)
	}
}

func TestDetailReadsArgumentsFolderAndOnlyTheVariablesAskedFor(t *testing.T) {
	proc, work := t.TempDir(), t.TempDir()
	dir := filepath.Join(proc, "42")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"cmdline": "go\x00test\x00\x00./...\x00",
		"environ": "TOKEN=hidden\x00IBX_LOCAL=needs a=b\x00",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(work, filepath.Join(dir, "cwd")); err != nil {
		t.Fatal(err)
	}
	got := readings.System{Proc: proc}.Detail(42, "IBX_LOCAL", "OTHER")
	want := readings.Detail{Args: []string{"go", "test", "", "./..."}, Dir: work, Env: map[string]string{"IBX_LOCAL": "needs a=b"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Detail = %+v, want %+v", got, want)
	}
	if got := (readings.System{Proc: proc}).Detail(43); !reflect.DeepEqual(got, readings.Detail{}) {
		t.Errorf("Detail of a program that ended = %+v, want nothing", got)
	}
}
