package run

import (
	"cmp"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/availability"
	"github.com/QuantumFF/ibx/internal/runlog"
)

const startSlack = 2 * time.Second

func explainLocal(stateDir string, commands []availability.LocalCommand) error {
	if len(commands) == 0 {
		return nil
	}
	kept, err := runlog.Read(stateDir, runlog.Filter{Kind: runlog.KindLocal})
	if err != nil {
		return err
	}
	bare := make([]string, len(kept))
	for i, e := range kept {
		bare[i] = withoutQuoting(e.Command)
	}
	for i := range commands {
		c := &commands[i]
		script := withoutQuoting(c.Script)
		for j := len(kept) - 1; j >= 0; j-- {
			e := kept[j]
			if e.Session != c.Session || bare[j] == "" || e.Start.After(c.Started.Add(startSlack)) || !strings.Contains(script, bare[j]) {
				continue
			}
			c.Command, c.Reason = e.Command, cmp.Or(c.Reason, e.Reason)
			break
		}
	}
	return nil
}

var quoting = strings.NewReplacer("'", "", `"`, "", `\`, "", " ", "", "\t", "", "\n", "")

func withoutQuoting(command string) string {
	return quoting.Replace(command)
}
