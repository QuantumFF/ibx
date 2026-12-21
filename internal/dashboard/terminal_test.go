package dashboard_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/dashboard"
)

func TestTheAPISaysWhetherATerminalStartedTheDashboard(t *testing.T) {
	t.Parallel()
	for want, o := range map[string]dashboard.Options{`{"started":true}`: fromTerminal(), `{"started":false}`: defaults()} {
		s := open(t, newProjects(), o)
		if status, body := s.get(t, "/api/terminal"); status != http.StatusOK || strings.TrimSpace(body) != want {
			t.Errorf("/api/terminal answered %d %q, want %s", status, body, want)
		}
	}
}
