package harness_test

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

func TestAWrittenProgramStartsWhileOtherTestsStartPrograms(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	var writers sync.WaitGroup
	for writer := range 8 {
		writers.Go(func() {
			for i := range 100 {
				program := filepath.Join(dir, fmt.Sprintf("%d-%d", writer, i))
				harness.WriteProgram(t, program, []byte("#!/bin/sh\n"))
				if err := exec.Command(program).Run(); err != nil {
					t.Errorf("starting a program just written: %v", err)
				}
			}
		})
	}
	writers.Wait()
}
