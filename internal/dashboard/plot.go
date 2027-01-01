package dashboard

import (
	"math"
	"slices"
	"time"

	"github.com/QuantumFF/ibx/internal/commandline"
	"github.com/QuantumFF/ibx/internal/dashboard/api"
	"github.com/QuantumFF/ibx/internal/runlog"
)

const (
	plotColumns       = 300
	plotRowsPerDecade = 6
)

type spot struct {
	column  int64
	row     int
	outcome outcome
}

func plotOf(runs []runlog.Entry, f runlog.Filter, now time.Time) api.Plot {
	p := api.Plot{Dots: []api.Dot{}}
	if len(runs) == 0 {
		return p
	}
	from, to := f.Since, now
	if from.IsZero() {
		from = slices.MinFunc(runs, func(a, b runlog.Entry) int { return a.Start.Compare(b.Start) }).Start
	}
	if !f.Until.IsZero() && f.Until.Before(now) {
		to = f.Until
	}
	width := columnWidth(to.Sub(from))
	p.From, p.To = from.Truncate(width), to.Truncate(width).Add(width)
	taken := map[spot]bool{}
	for _, e := range slices.Backward(runs) {
		took := ms(e.Duration())
		if took <= 0 {
			continue
		}
		at := spot{
			column:  int64(e.Start.Sub(p.From) / width),
			row:     int(math.Floor(math.Log10(took) * plotRowsPerDecade)),
			outcome: outcomeOf(e),
		}
		if taken[at] {
			continue
		}
		taken[at] = true
		p.Dots = append(p.Dots, api.Dot{Run: e.Run, Title: commandline.Title(e.Command), Start: e.Start, TookMs: took, Outcome: string(at.outcome)})
	}
	return p
}

func columnWidth(length time.Duration) time.Duration {
	width := time.Second
	for width*plotColumns < length {
		width *= 2
	}
	return width
}
