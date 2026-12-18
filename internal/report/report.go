package report

import (
	"fmt"
	"os"
)

const (
	Prefix     = "ibx: "
	IBXFailure = 125
	LostRun    = 122
)

func Say(message string) {
	_, _ = fmt.Fprintln(os.Stderr, Prefix+message)
}

func Fail(message string) {
	Say(message)
	os.Exit(IBXFailure)
}
