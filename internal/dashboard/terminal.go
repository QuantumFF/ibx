package dashboard

import (
	"net/http"

	"github.com/QuantumFF/ibx/internal/dashboard/api"
)

func (s *Server) terminal(w http.ResponseWriter, _ *http.Request) {
	answer(w, api.Terminal{Started: s.desk.give}, nil)
}

func (s *Server) byPerson(refusal string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.desk.give {
			http.Error(w, refusal, http.StatusForbidden)
			return
		}
		next(w, r)
	}
}
