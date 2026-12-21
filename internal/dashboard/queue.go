package dashboard

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/QuantumFF/ibx/internal/dashboard/api"
	"github.com/QuantumFF/ibx/internal/run"
)

func (s *Server) queue(url.Values) (any, error) {
	queued, err := s.ops.Queue()
	return queuedJSON(queued), err
}

func queuedJSON(queued []run.Queued) []api.Queued {
	list := make([]api.Queued, 0, len(queued))
	for _, q := range queued {
		list = append(list, api.Queued{Machine: q.Machine, Position: q.Position, Reason: q.Reason, Run: q.Run, Command: q.Command, Checkout: q.Checkout, From: q.From, Since: q.Since, Order: q.Order})
	}
	return list
}

type queueView struct {
	Machines []machineQueue
	Error    string
}

type machineQueue struct {
	Machine string
	Runs    []queuedRun
}

type queuedRun struct {
	run.Queued
	Up   int
	Down int
	Last bool
}

func loadQueue(ops Operations, _ url.Values) (any, error) {
	queued, err := ops.Queue()
	v := queueView{}
	if err != nil {
		v.Error = err.Error()
	}
	for _, q := range queued {
		if n := len(v.Machines); n == 0 || v.Machines[n-1].Machine != q.Machine {
			v.Machines = append(v.Machines, machineQueue{Machine: q.Machine})
		}
		m := &v.Machines[len(v.Machines)-1]
		m.Runs = append(m.Runs, queuedRun{Queued: q, Up: q.Position - 1, Down: q.Position + 1})
	}
	for i := range v.Machines {
		runs := v.Machines[i].Runs
		runs[len(runs)-1].Last = true
	}
	return v, nil
}

func (s *Server) moveInQueue(w http.ResponseWriter, r *http.Request) {
	position, err := strconv.Atoi(r.PostFormValue("position"))
	if err != nil {
		s.show(w, s.page("/queue"), nil, nil, &notice{Text: "The position must be a number; the first place in the Queue is 1.", Problem: true}, http.StatusBadRequest)
		return
	}
	if err := s.ops.MoveInQueue(r.PostFormValue("run"), position); err != nil {
		s.show(w, s.page("/queue"), nil, nil, problem(err), http.StatusConflict)
		return
	}
	http.Redirect(w, r, "/queue", http.StatusSeeOther)
}
