package run_test

import (
	"errors"
	"io/fs"
	"strings"
	"syscall"
	"testing"

	"github.com/QuantumFF/ibx/internal/run"
)

func TestExplainNamesTheSandboxWhenIBXCantWriteItsFiles(t *testing.T) {
	err := &fs.PathError{Op: "open", Path: "/home/me/.local/state/ibx/runs.lock", Err: syscall.EROFS}
	got := run.Explain(err)
	if !strings.HasPrefix(got, err.Error()) {
		t.Fatalf("Explain(%v) = %q, want the error first", err, got)
	}
	for _, want := range []string{"sandbox", "ibx hook install"} {
		if !strings.Contains(got, want) {
			t.Errorf("Explain(%v) = %q, want it to mention %q", err, got, want)
		}
	}
}

func TestExplainLeavesOtherErrorsAsTheyAre(t *testing.T) {
	err := errors.New("no Machine can take this Run")
	if got := run.Explain(err); got != err.Error() {
		t.Fatalf("Explain(%v) = %q, want %q", err, got, err.Error())
	}
}
