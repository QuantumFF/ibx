package run

import (
	"fmt"
	"slices"
	"time"

	"github.com/QuantumFF/ibx/internal/runlog"
	"github.com/QuantumFF/ibx/internal/settings"
)

const (
	shortUnder     = 10 * time.Second
	pastRuns       = 5
	pastRunsToTell = 3
)

type estimate struct {
	short  string
	memory uint64
}

func estimateNeeds(s settings.Settings, command string, earlier []runlog.Entry) estimate {
	var runs []runlog.Entry
	for _, e := range slices.Backward(earlier) {
		if len(runs) == pastRuns {
			break
		}
		if measured(e) {
			runs = append(runs, e)
		}
	}
	var est estimate
	switch {
	case s.ForCommand(command).Short:
		est.short = "the Project marks it short"
	case len(runs) >= pastRunsToTell:
		if typical := median(runs); typical < shortUnder {
			est.short = fmt.Sprintf("its last %d Runs took %s at the median", len(runs), typical.Round(100*time.Millisecond))
		}
	}
	for _, e := range runs {
		est.memory = max(est.memory, e.Memory)
	}
	if est.memory == 0 {
		est.memory = uint64(s.Memory)
	}
	return est
}

func measured(e runlog.Entry) bool {
	return e.Kind == runlog.KindRun && e.ExitCode != nil && e.Error == "" && !e.Lost && !e.Moved && !e.Rejoined && e.Timing != nil && e.Timing.Command > 0
}

func median(runs []runlog.Entry) time.Duration {
	took := make([]time.Duration, len(runs))
	for i, e := range runs {
		took[i] = time.Duration(float64(e.Timing.Command) * float64(time.Millisecond))
	}
	slices.Sort(took)
	return took[len(took)/2]
}
