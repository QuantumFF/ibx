package main_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

func TestMain(m *testing.M) {
	harness.Main(m)
}

const ibxFailure = 125

func run(t testing.TB, cmd *exec.Cmd) (exit int, stdout, stderr string) {
	t.Helper()
	var out, errOut strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exitErr):
		exit = exitErr.ExitCode()
	default:
		t.Fatalf("%s: %v", cmd, err)
	}
	return exit, out.String(), errOut.String()
}

func hasIBXPrefix(stderr string) bool {
	return strings.HasPrefix(stderr, "ibx: ") || strings.Contains(stderr, "\nibx: ")
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}
