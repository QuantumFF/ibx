package wsl_test

import (
	"testing"

	"github.com/QuantumFF/ibx/internal/wsl"
)

func TestDetected(t *testing.T) {
	noEnv := func(string) string { return "" }
	distro := func(name string) string {
		if name == "WSL_DISTRO_NAME" {
			return "Ubuntu"
		}
		return ""
	}
	cases := []struct {
		name      string
		getenv    func(string) string
		osRelease string
		want      bool
	}{
		{"WSL 2 kernel", noEnv, "5.15.167.4-microsoft-standard-WSL2\n", true},
		{"WSL 1 kernel", noEnv, "4.4.0-19041-Microsoft\n", true},
		{"distro variable", distro, "", true},
		{"plain Linux", noEnv, "6.12.1-arch1-1\n", false},
	}
	for _, c := range cases {
		if got := wsl.Detected(c.getenv, c.osRelease); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
