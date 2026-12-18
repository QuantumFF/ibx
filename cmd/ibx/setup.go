package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/setup"
)

func setupCommand(args []string) error {
	d := resolveDirs()
	switch {
	case len(args) == 2 && args[0] == "share":
		content, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		if err := setup.SaveShared(d.Config, args[1], content); err != nil {
			return err
		}
		fmt.Printf("Saved %s. Projects that list %q under setup.shared run it once on each Machine.\n", setup.SharedFile(d.Config, args[1]), args[1])
		return nil
	case len(args) == 1 && args[0] == "retry":
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		return run.RetrySetups(d, wd, os.Stdout)
	}
	return errors.New(usage)
}
