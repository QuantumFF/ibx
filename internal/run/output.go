package run

import (
	"fmt"
	"sync"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
)

type Chunk struct {
	Stderr bool   `json:"stderr,omitempty"`
	Text   string `json:"text"`
}

type Output struct {
	Machine string `json:"machine"`
	helper.Output
	Chunks []Chunk `json:"chunks"`
}

type chunks struct {
	list   *[]Chunk
	stderr bool
}

func (c chunks) Write(p []byte) (int, error) {
	l := *c.list
	if n := len(l); n > 0 && l[n-1].Stderr == c.stderr {
		l[n-1].Text += string(p)
	} else {
		*c.list = append(l, Chunk{Stderr: c.stderr, Text: string(p)})
	}
	return len(p), nil
}

func ReadOutput(d dirs.Dirs, id string, tail int64) (Output, error) {
	found := map[string]Output{}
	var mu sync.Mutex
	answers, err := eachMachine(d, func(h helper.Helper) error {
		var list []Chunk
		o, err := h.Read(id, 0, tail, chunks{list: &list}, chunks{list: &list, stderr: true})
		if err == nil && o.Kept {
			mu.Lock()
			defer mu.Unlock()
			found[h.Machine.Name] = Output{Machine: h.Machine.Name, Output: o, Chunks: list}
		}
		return err
	})
	if err != nil {
		return Output{}, err
	}
	var best *Output
	for _, a := range answers {
		if o, ok := found[a.machine.Name]; ok && (best == nil || best.Run.Finished && !o.Run.Finished) {
			best = &o
		}
	}
	if best != nil {
		return *best, nil
	}
	const kept = "a finished Run's output stays on its Machine only for the unattended limit, 5 minutes unless the Machine's settings change it"
	if err := failures(answers); err != nil {
		return Output{}, fmt.Errorf("no Machine that answered keeps the output of the Run %s, and some didn't answer; %s: %w", id, kept, err)
	}
	return Output{}, fmt.Errorf("no Machine in the Pool keeps the output of the Run %s; %s", id, kept)
}
