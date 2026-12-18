package readings_test

import (
	"testing"

	"github.com/QuantumFF/ibx/internal/readings"
)

func TestParseShellReadsMeminfoAndDF(t *testing.T) {
	output := "MemTotal:       16384 kB\nMemFree:         1024 kB\nMemAvailable:    8192 kB\n" +
		"--ibx-readings--\n" +
		"Filesystem     1024-blocks    Used Available Capacity Mounted on\n/dev/my disk        1000     400       500      45% /home/me\n"
	disk, memory, err := readings.ParseShell(output)
	if err != nil {
		t.Fatal(err)
	}
	if want := (readings.Disk{Total: 1000 * 1024, Free: 500 * 1024}); disk != want {
		t.Errorf("disk %+v, want %+v", disk, want)
	}
	if want := (readings.Memory{Total: 16384 * 1024, Available: 8192 * 1024}); memory != want {
		t.Errorf("memory %+v, want %+v", memory, want)
	}
}
