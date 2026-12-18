package readings_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/readings"
)

func TestOverrideReplacesOnlyTheReadingsItNames(t *testing.T) {
	dir := t.TempDir()
	o := readings.NewOverride(readings.NewSystem(), dir)
	if got := o.Now(); time.Since(got).Abs() > time.Minute {
		t.Errorf("with no override file, Now() = %v, want the real time", got)
	}

	content := `{"now": "2030-05-01T12:00:00Z", "disk": {"total": 1000, "free": 50}, "programs": [{"pid": 7, "name": "steam"}]}`
	if err := os.WriteFile(filepath.Join(dir, readings.OverrideFile), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	if got, want := o.Now(), time.Date(2030, 5, 1, 12, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Now() = %v, want %v", got, want)
	}
	if d, err := o.Disk(dir); err != nil || d.FreeShare() != 0.05 {
		t.Errorf("Disk() = %+v, %v; want 5%% free", d, err)
	}
	if p, err := o.Programs(); err != nil || len(p) != 1 || p[0].Name != "steam" {
		t.Errorf("Programs() = %+v, %v; want only steam", p, err)
	}
	if m, err := o.Memory(); err != nil || m.Total == 0 {
		t.Errorf("Memory() = %+v, %v; want the real reading", m, err)
	}
}
