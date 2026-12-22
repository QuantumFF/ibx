package run

import (
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/chooser"
	"github.com/QuantumFF/ibx/internal/dirs"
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
