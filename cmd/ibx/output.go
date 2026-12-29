package main

import (
	"os"

	"github.com/QuantumFF/ibx/internal/answers"
	"github.com/QuantumFF/ibx/internal/run"
)

func showOutput(id string) error {
	o, err := run.ReadOutput(resolveDirs(), answers.InFull, id, 0)
	if err != nil {
		return err
	}
	for _, c := range o.Chunks {
		w := os.Stdout
		if c.Stderr {
			w = os.Stderr
		}
		if _, err := w.WriteString(c.Text); err != nil {
			return err
		}
	}
	return nil
}
