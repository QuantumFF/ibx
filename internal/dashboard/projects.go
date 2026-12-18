package dashboard

import (
	"net/http"
	"net/url"
	"strings"
)

const settingsLimit = 1 << 20

type projectsView struct {
	Projects []ProjectState
	Draft    string
	Invalid  string
}

func (v projectsView) Settings(c CheckoutState) string {
	if c.Root == v.Invalid {
		return v.Draft
	}
	return c.Settings
}

func loadProjects(ops Operations) (any, error) {
	projects, err := ops.Projects()
	return projectsView{Projects: projects}, err
}

type action func(Operations, url.Values) (string, error)

func (s *Server) projectRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) {
		projects, err := s.ops.Projects()
		answer(w, projects, err)
	})
	actions := map[string]action{
		"settings": func(ops Operations, f url.Values) (string, error) {
			return ops.SaveSettings(f.Get("checkout"), []byte(strings.ReplaceAll(f.Get("settings"), "\r\n", "\n")))
		},
		"secrets/set": func(ops Operations, f url.Values) (string, error) {
			return ops.SetSecret(f.Get("project"), f.Get("name"), f.Get("value"))
		},
		"secrets/delete": func(ops Operations, f url.Values) (string, error) {
			return ops.DeleteSecret(f.Get("project"), f.Get("name"))
		},
		"permissions/allow": func(ops Operations, f url.Values) (string, error) {
			return ops.Allow(f.Get("project"), f.Get("machine"))
		},
		"permissions/withdraw": func(ops Operations, f url.Values) (string, error) {
			return ops.Withdraw(f.Get("project"), f.Get("machine"))
		},
	}
	for path, do := range actions {
		mux.HandleFunc("POST /projects/"+path, func(w http.ResponseWriter, r *http.Request) {
			s.act(w, r, do)
		})
	}
}

func (s *Server) act(w http.ResponseWriter, r *http.Request, do action) {
	r.Body = http.MaxBytesReader(w, r.Body, settingsLimit)
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	message, err := do(s.ops, r.PostForm)
	if err == nil {
		http.Redirect(w, r, "/projects/?"+url.Values{"notice": {message}}.Encode(), http.StatusSeeOther)
		return
	}
	p := s.page("/projects/")
	projects, loadErr := s.ops.Projects()
	if loadErr != nil {
		http.Error(w, loadErr.Error(), http.StatusInternalServerError)
		return
	}
	data := projectsView{Projects: projects}
	if r.PostForm.Has("settings") {
		data.Invalid, data.Draft = r.PostForm.Get("checkout"), strings.ReplaceAll(r.PostForm.Get("settings"), "\r\n", "\n")
	}
	s.writePage(w, view{Page: p, Pages: s.pages, Data: data, Notice: &notice{Text: err.Error(), Problem: true}}, http.StatusUnprocessableEntity)
}
