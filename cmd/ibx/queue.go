package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/answers"
	"github.com/QuantumFF/ibx/internal/run"
)

func queueCommand(args []string) error {
	switch {
	case len(args) == 0:
		queued, err := run.Queue(resolveDirs(), answers.InFull)
		for _, q := range queued {
			waited := time.Since(q.Since).Round(time.Second)
			fmt.Println(strings.Join([]string{q.Machine, strconv.Itoa(q.Position), q.Run, waited.String(), q.From, q.Checkout, q.Command}, "\t"))
		}
		return err
	case len(args) == 3 && args[0] == "move":
		position, err := strconv.Atoi(args[2])
		if err != nil {
			return fmt.Errorf("%q is not a position in the Queue; the first is 1", args[2])
		}
		return run.MoveInQueue(resolveDirs(), args[1], position)
	}
	return errors.New("usage: ibx queue | ibx queue move RUN POSITION")
}
