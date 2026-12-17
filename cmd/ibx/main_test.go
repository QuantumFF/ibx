package main_test

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// build compiles ibx once for a test, so tests run the same program a person does.
func build(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "ibx")
	if out, err := exec.Command("go", "build", "-ldflags", "-X main.version=1.2.3", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func TestVersion(t *testing.T) {
	out, err := exec.Command(build(t), "version").Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out); got != "ibx 1.2.3\n" {
		t.Errorf("got %q, want %q", got, "ibx 1.2.3\n")
	}
}

func TestUnknownCommandFails(t *testing.T) {
	var stderr strings.Builder
	cmd := exec.Command(build(t), "nonsense")
	cmd.Stderr = &stderr

	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 2 {
		t.Errorf("got %v, want exit code 2", err)
	}
	if !strings.HasPrefix(stderr.String(), "ibx: ") {
		t.Errorf("got stderr %q, want it to start with %q", stderr.String(), "ibx: ")
	}
}
