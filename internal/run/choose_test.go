package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/chooser"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/harness"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/setup"
	"github.com/QuantumFF/ibx/internal/stalls"
)

func TestAStallRecordedWhileAMachineAnswersKeepsTheRunAway(t *testing.T) {
	state := t.TempDir()
	r := &remoteRun{req: Request{Dirs: dirs.Dirs{State: state}}, entry: &runlog.Entry{Run: "1"}}
	pool := []remote.Machine{{Name: "invalid.invalid"}}
	answers := []chooser.Machine{{Name: "invalid.invalid", Cores: 8, MemoryTotal: 16 << 30, MemoryAvailable: 12 << 30}}
	if err := stalls.Remember(state, "invalid.invalid", "went silent"); err != nil {
		t.Fatal(err)
	}

	_, _, held, choice, err := r.reserve(pool, answers, make([]helper.Helper, 1), make([][]setup.Script, 1))

	if err != nil || held != nil || !choice.Wait() || !strings.Contains(choice.Reason, "a copy to it stalled") {
		t.Errorf("reserve() = %v, %+v, %v; want no Machine, because of the stalled copy", held, choice, err)
	}
}

func TestAStallRecordedDuringAReservationGivesThePlaceBack(t *testing.T) {
	state, machineState, bin := t.TempDir(), t.TempDir(), t.TempDir()
	ssh := `#!/bin/sh
mkdir -p '` + state + `/stalls'
printf '{"at":"%s","error":"went silent"}' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > '` + state + `/stalls/desk.json'
for script; do :; done
exec sh -c "$script"
`
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(ssh), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	desk := remote.Machine{Name: "desk"}
	r := &remoteRun{req: Request{Dirs: dirs.Dirs{State: state}}, entry: &runlog.Entry{Run: "1"}}
	answers := []chooser.Machine{{Name: desk.Name, Cores: 8, MemoryTotal: 16 << 30, MemoryAvailable: 12 << 30}}
	helpers := []helper.Helper{{Machine: desk, Path: harness.BuildTestIBX(t), State: machineState}}

	_, _, held, choice, err := r.reserve([]remote.Machine{desk}, answers, helpers, make([][]setup.Script, 1))

	if err != nil || held != nil || !strings.Contains(choice.Reason, "a copy to it stalled") {
		t.Errorf("reserve() = %v, %+v, %v; want no Machine, because of the stalled copy", held, choice, err)
	}
	left, err := os.ReadDir(filepath.Join(machineState, "reservations"))
	if err != nil || len(left) != 0 {
		t.Errorf("the Machine still holds the reservations %v, %v; want the folder empty", left, err)
	}
}

func TestMain(m *testing.M) { harness.Main(m) }
