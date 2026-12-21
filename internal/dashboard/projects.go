package dashboard

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/QuantumFF/ibx/internal/dashboard/api"
)

const projectsPath = "/projects"

func (s *Server) projects(url.Values) (any, error) {
	states, err := s.ops.Projects()
	list := make([]api.Project, 0, len(states))
	for _, p := range states {
		shown := api.Project{ID: p.ID, SecretsProblem: p.SecretsProblem, Checkouts: []api.Checkout{}, Secrets: []api.ProjectSecret{}, Machines: []api.Permission{}}
		for _, c := range p.Checkouts {
			withheld := c.Withheld
			if withheld == nil {
				withheld = []string{}
			}
			shown.Checkouts = append(shown.Checkouts, api.Checkout{Root: c.Root, Settings: c.Settings, Exists: c.Exists, Trust: c.Trust, Problem: c.Problem, Withheld: withheld})
		}
		for _, secret := range p.Secrets {
			shown.Secrets = append(shown.Secrets, api.ProjectSecret{Name: secret.Name, Commands: secret.Commands, Saved: secret.Saved})
		}
		for _, m := range p.Machines {
			shown.Machines = append(shown.Machines, api.Permission{Machine: m.Machine, Allowed: m.Allowed, Given: m.Given})
		}
		list = append(list, shown)
	}
	return list, err
}

func (s *Server) projectRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/projects/settings", act(func(r api.SaveSettings) (string, error) {
		return s.ops.SaveSettings(r.Checkout, []byte(strings.ReplaceAll(r.Settings, "\r\n", "\n")))
	}))
	mux.Handle("POST /api/projects/secrets/set", s.inTerminal(errors.New(refusedWithoutTerminal("save Project Secrets", "ibx secret set NAME")), act(func(r api.SetSecret) (string, error) {
		return s.ops.SetSecret(r.Project, r.Name, r.Value)
	})))
	mux.HandleFunc("POST /api/projects/secrets/delete", act(func(r api.DeleteSecret) (string, error) {
		return s.ops.DeleteSecret(r.Project, r.Name)
	}))
	mux.Handle("POST /api/projects/permissions/allow", s.inTerminal(errors.New(refusedWithoutTerminal("give permissions", "ibx permission allow MACHINE")), act(func(r api.ChangePermission) (string, error) {
		return s.ops.Allow(r.Project, r.Machine)
	})))
	mux.HandleFunc("POST /api/projects/permissions/withdraw", act(func(r api.ChangePermission) (string, error) {
		return s.ops.Withdraw(r.Project, r.Machine)
	}))
}
