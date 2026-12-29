package machine

import (
	"sync"

	"github.com/QuantumFF/ibx/internal/answers"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
)

type Configured struct {
	Name         string
	Sender       bool
	Settings     helper.Settings
	Unchangeable string
}

func Overview(d dirs.Dirs, patience answers.Patience[helper.Settings]) ([]Configured, error) {
	machines, err := Pool(d)
	if err != nil {
		return nil, err
	}
	out := make([]Configured, len(machines))
	var wg sync.WaitGroup
	for i, m := range machines {
		out[i] = Configured{Name: m.Name, Sender: m.Here}
		wg.Go(func() {
			settings, err := patience(m, "", func() (helper.Settings, error) { return machineSettings(m, d, nil) })
			if err := explainOffline(m.Name, err); err != nil {
				out[i].Unchangeable = err.Error()
				return
			}
			out[i].Settings = settings
		})
	}
	wg.Wait()
	return out, nil
}
