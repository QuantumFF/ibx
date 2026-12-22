package dashboard

import (
	"net/http"
	"net/url"

	"github.com/QuantumFF/ibx/internal/dashboard/api"
)

func (s *Server) dashboard(url.Values) (any, error) {
	return api.Dashboard{Terminal: s.options.Approve}, nil
}

func (s *Server) inTerminal(refusal error, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.options.Approve {
			http.Error(w, refusal.Error(), http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}
