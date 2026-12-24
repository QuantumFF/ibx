package dashboard

import (
	"net/http"
	"net/url"

	"github.com/QuantumFF/ibx/internal/dashboard/api"
)

func (s *Server) updates(url.Values) (any, error) {
	u, err := s.ops.Updates()
	if err != nil {
		return nil, err
	}
	return api.Updates{
		Running: u.Running, Installed: u.Installed, Program: u.Program, Refusal: u.Refusal, Automatic: u.Automatic,
		Checked: u.Checked, Updated: u.Updated, Problem: u.Problem, Previous: u.Previous, Skipping: u.Skipping, Unsigned: u.Unsigned,
	}, nil
}

func (s *Server) updateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/updates/install", act(func(struct{}) (string, error) {
		return s.ops.InstallUpdate()
	}))
	mux.HandleFunc("POST /api/updates/rollback", act(func(struct{}) (string, error) {
		return s.ops.RollBackUpdate()
	}))
	mux.HandleFunc("POST /api/updates/automatic", act(func(r api.SetAutomaticUpdates) (string, error) {
		return s.ops.SetAutomaticUpdates(r.On)
	}))
}
