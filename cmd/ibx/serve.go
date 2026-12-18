package main

import (
	"strconv"

	"github.com/QuantumFF/ibx/internal/report"
)

func port(arg string) int {
	n, err := strconv.Atoi(arg)
	if err != nil || n < 1 || n > 65535 {
		report.Fail("ibx serve needs a port from 1 to 65535 before the command, not " + strconv.Quote(arg))
	}
	return n
}
