package dashboard

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/QuantumFF/ibx/internal/sudo"
)

var errListsOnly = errors.New("this dashboard started without an interactive terminal, so it only lists what waits. A person approves by starting `ibx dashboard` in an interactive terminal, or with `ibx approve NAME` in one")

func refusedWithoutTerminal(what, command string) string {
	return fmt.Sprintf("this dashboard started without an interactive terminal, so it doesn't %s. A person does that by starting `ibx dashboard` in an interactive terminal, or with `%s` in one", what, command)
}

func gives(ops Operations) bool {
	d, ok := ops.(*desk)
	return ok && d.give
}

type desk struct {
	Operations
	give      bool
	mu        sync.Mutex
	passwords []sudo.PasswordStep
}

type approvalsView struct {
	Give      bool
	Passwords []sudo.PasswordStep
	Requests  []shownApproval
}

type shownApproval struct {
	ID      string
	Summary string
	Detail  string
	Buttons []button
}

type button struct {
	ID     string
	Answer string
	Label  string
}

func loadApprovals(ops Operations, _ url.Values) (any, error) {
	requests, err := ops.Approvals()
	if err != nil {
		return nil, err
	}
	v := approvalsView{}
	if d, ok := ops.(*desk); ok {
		d.mu.Lock()
		v.Give, v.Passwords = d.give, slices.Clone(d.passwords)
		d.mu.Unlock()
	}
	for _, r := range requests {
		shown := shownApproval{ID: r.ID, Summary: r.Summary, Detail: r.Detail}
		for _, c := range r.Choices() {
			label := "Approve"
			if c.Answer != "y" {
				label += " " + strings.TrimPrefix(c.Means, "yes, ")
			}
			shown.Buttons = append(shown.Buttons, button{ID: "approve-" + r.ID + "-" + c.Answer, Answer: c.Answer, Label: label})
		}
		v.Requests = append(v.Requests, shown)
	}
	return v, nil
}

func (d *desk) ask(step sudo.PasswordStep) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.passwords = slices.DeleteFunc(d.passwords, func(p sudo.PasswordStep) bool { return p.Machine == step.Machine })
	d.passwords = append(d.passwords, step)
}

func (d *desk) asking(machine string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.ContainsFunc(d.passwords, func(p sudo.PasswordStep) bool { return p.Machine == machine })
}

func (d *desk) answered(machine string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.passwords = slices.DeleteFunc(d.passwords, func(p sudo.PasswordStep) bool { return p.Machine == machine })
}

const approvalsPath = "/approvals"

func (s *Server) approve(w http.ResponseWriter, r *http.Request) {
	if !s.desk.give {
		http.Error(w, errListsOnly.Error(), http.StatusForbidden)
		return
	}
	granted, err := s.desk.Approve(r.PathValue("id"), r.PostFormValue("answer"))
	if err != nil {
		s.show(w, s.page(approvalsPath), nil, nil, &notice{Text: "Not approved: " + err.Error(), Problem: true}, http.StatusUnprocessableEntity)
		return
	}
	text := "Approved: " + granted.Summary + "."
	if granted.Machine != "" {
		next, err := s.desk.followUp(granted.Machine)
		if err != nil {
			s.show(w, s.page(approvalsPath), nil, nil, &notice{Text: text + " " + err.Error(), Problem: true}, http.StatusBadGateway)
			return
		}
		text += next
	}
	s.done(w, r, approvalsPath, nil, text)
}

func (d *desk) followUp(machine string) (string, error) {
	next, err := d.AfterApproval(machine)
	switch {
	case err != nil:
		return "", err
	case next.Ask != nil:
		d.ask(*next.Ask)
		return " Type the sudo password below.", nil
	case next.Said != "":
		return " " + next.Said, nil
	}
	return "", nil
}

func (s *Server) password(w http.ResponseWriter, r *http.Request) {
	if !s.desk.give {
		http.Error(w, errListsOnly.Error(), http.StatusForbidden)
		return
	}
	machine := r.PathValue("machine")
	if !s.desk.asking(machine) {
		http.Error(w, "Nothing asks for the sudo password of "+machine+" here.", http.StatusNotFound)
		return
	}
	if r.PostFormValue("action") == "skip" {
		s.desk.answered(machine)
		s.done(w, r, approvalsPath, nil, "ibx didn't take the sudo password for "+machine+". A Run that needs it asks in an interactive terminal, and `ibx sudo password "+machine+"` saves it.")
		return
	}
	said, worked, err := s.desk.KeepSudoPassword(machine, r.PostFormValue("password"), r.PostFormValue("save") == "yes")
	switch {
	case err != nil:
		s.show(w, s.page(approvalsPath), nil, nil, problem(err), http.StatusBadGateway)
	case !worked:
		s.show(w, s.page(approvalsPath), nil, nil, &notice{Text: said, Problem: true}, http.StatusUnprocessableEntity)
	default:
		s.desk.answered(machine)
		s.done(w, r, approvalsPath, nil, said)
	}
}

func (s *Server) approvalRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+approvalsPath+"/password/{machine}", s.password)
	mux.HandleFunc("POST "+approvalsPath+"/{id}", s.approve)
}
