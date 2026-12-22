package dashboard_test

import (
	"encoding/json"
	"testing"

	"github.com/QuantumFF/ibx/internal/dashboard/api"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/readings"
	"github.com/QuantumFF/ibx/internal/run"
)

type storing struct{ pool }

func (storing) Machines() ([]run.MachineStatus, error) {
	return []run.MachineStatus{{Name: "desk", Reached: true, Report: &helper.Report{
		Cores:   8,
		Disk:    readings.Disk{Total: 400 << 30, Free: 100 << 30},
		Mirrors: []mirrors.Listed{{Mirror: "/src/app", LastUsed: started}},
		Runs:    []helper.RunInfo{{Run: "r1", Command: "cd /src/app && pnpm test", Dir: "/src/app", Started: started}},
	}}}, nil
}

func TestThePoolAPIGivesEachMachinesStorageAndWhatItsRunsAre(t *testing.T) {
	s := open(t, storing{}, defaults())
	_, body := s.get(t, "/api/pool")
	var got api.Pool
	if err := json.Unmarshal([]byte(body), &got); err != nil || len(got.Machines) != 1 || got.Machines[0].Report == nil {
		t.Fatalf("/api/pool answered %q: %v", body, err)
	}
	r := got.Machines[0].Report
	if r.DiskUsed != 300<<30 || r.DiskFree != 100<<30 || r.DiskTotal != 400<<30 || r.DiskPercent != 75 {
		t.Errorf("the storage is %+v, want 300 GiB of 400 GiB used", r)
	}
	if len(r.Mirrors) != 1 || r.Mirrors[0].Checkout != "/src/app" || !r.Mirrors[0].LastUsed.Equal(started) {
		t.Errorf("the Mirrors are %+v", r.Mirrors)
	}
	if c := got.Machines[0].Current; len(c) != 1 || c[0].Title != "pnpm test" || c[0].Checkout != "/src/app" || !c[0].Started.Equal(started) {
		t.Errorf("the Runs are %+v", c)
	}
}
