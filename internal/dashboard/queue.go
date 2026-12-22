package dashboard

import (
	"fmt"
	"net/url"
	"slices"

	"github.com/QuantumFF/ibx/internal/commandline"
	"github.com/QuantumFF/ibx/internal/dashboard/api"
	"github.com/QuantumFF/ibx/internal/run"
)

func (s *Server) queue(url.Values) (any, error) {
	queued, err := s.ops.Queue()
	if len(queued) == 0 {
		return []api.Queued(nil), err
	}
	return queuedJSON(queued), err
}

func queuedJSON(queued []run.Queued) []api.Queued {
	list := make([]api.Queued, 0, len(queued))
	for _, q := range queued {
		list = append(list, api.Queued{Machine: q.Machine, Position: q.Position, Reason: q.Reason, Run: q.Run, Command: q.Command, Title: commandline.Title(q.Command), Checkout: q.Checkout, From: q.From, Since: q.Since, Order: q.Order})
	}
	return list
}

func (s *Server) moveInQueue(m api.Move) (string, error) {
	before, _ := s.ops.Queue()
	if err := s.ops.MoveInQueue(m.Run, m.Position); err != nil {
		return "", err
	}
	return moved(before, m), nil
}

func moved(before []run.Queued, m api.Move) string {
	i := slices.IndexFunc(before, func(q run.Queued) bool { return q.Run == m.Run })
	if i < 0 {
		return fmt.Sprintf("Moved the Run %s to number %d", m.Run, m.Position)
	}
	way := "to"
	switch was := before[i].Position; {
	case m.Position < was:
		way = "up to"
	case m.Position > was:
		way = "down to"
	}
	return fmt.Sprintf("Moved %s %s number %d", commandline.Title(before[i].Command), way, m.Position)
}
