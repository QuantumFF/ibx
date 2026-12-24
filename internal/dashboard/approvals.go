package dashboard

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/dashboard/api"
	"github.com/QuantumFF/ibx/internal/sudo"
)

var errListsOnly = errors.New("this dashboard started without an interactive terminal, so it only lists what waits. A person approves by starting `ibx dashboard` in an interactive terminal, or with `ibx approve NAME` in one")

func refusedWithoutTerminal(what, command string) string {
	return fmt.Sprintf("this dashboard started without an interactive terminal, so it doesn't %s. A person does that by starting `ibx dashboard` in an interactive terminal, or with `%s` in one", what, command)
}

type passwordStep struct {
	sudo.PasswordStep
	title   string
	command string
}

type desk struct {
	Operations
	give      bool
	mu        sync.Mutex
	passwords []passwordStep
}

func (s *Server) approvals(url.Values) (any, error) {
	requests, err := s.desk.Approvals()
	if err != nil {
		return nil, err
	}
	v := api.Approvals{Passwords: []api.PasswordStep{}, Requests: []api.Approval{}}
	s.desk.mu.Lock()
	for _, p := range s.desk.passwords {
		v.Passwords = append(v.Passwords, api.PasswordStep{Machine: p.Machine, Intro: p.Intro, Title: p.title, Command: p.command})
	}
	s.desk.mu.Unlock()
	for _, r := range requests {
		shown := api.Approval{ID: r.ID, Title: titleOf(r), File: r.File, Machine: r.Machine, Detail: r.Detail}
		for _, c := range r.Choices() {
			label := "Approve"
			if c.Answer != "y" {
				label += " " + strings.TrimPrefix(c.Means, "yes, ")
			}
			shown.Choices = append(shown.Choices, api.Choice{Answer: c.Answer, Label: label})
		}
		v.Requests = append(v.Requests, shown)
	}
	return v, nil
}

func titleOf(r approval.Request) string {
	return cmp.Or(r.Title, r.Summary)
}

func (d *desk) ask(step passwordStep) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.passwords = slices.DeleteFunc(d.passwords, func(p passwordStep) bool { return p.Machine == step.Machine })
	d.passwords = append(d.passwords, step)
}

func (d *desk) asking(machine string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.ContainsFunc(d.passwords, func(p passwordStep) bool { return p.Machine == machine })
}

func (d *desk) answered(machine string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.passwords = slices.DeleteFunc(d.passwords, func(p passwordStep) bool { return p.Machine == machine })
}

func (s *Server) approve(a api.Approve) (string, error) {
	granted, err := s.desk.Approve(a.ID, a.Answer)
	if err != nil {
		return "", errors.New("Not approved: " + err.Error())
	}
	if granted.Machine == "" {
		return "Approved the Project settings.", nil
	}
	text := "Approved on " + granted.Machine + "."
	if a.Answer != "y" {
		text = "Approved on every Machine."
	}
	next, err := s.desk.followUp(granted)
	if err != nil {
		return "", fmt.Errorf("%s %w", text, err)
	}
	return text + next, nil
}

func (d *desk) followUp(granted approval.Request) (string, error) {
	next, err := d.AfterApproval(granted.Machine)
	switch {
	case err != nil:
		return "", err
	case next.Ask != nil:
		d.ask(passwordStep{PasswordStep: *next.Ask, title: titleOf(granted), command: granted.Detail})
		return " sudo needs a password there, so give it below.", nil
	case next.Said != "":
		return " " + next.Said, nil
	}
	return "", nil
}

func (s *Server) password(p api.SudoPassword) (string, error) {
	if !s.desk.asking(p.Machine) {
		return "", errors.New("Nothing asks for the sudo password of " + p.Machine + " here.")
	}
	said, worked, err := s.desk.KeepSudoPassword(p.Machine, p.Password, p.Save)
	switch {
	case err != nil:
		return "", err
	case !worked:
		return "", errors.New(said)
	}
	s.desk.answered(p.Machine)
	return said, nil
}

func (s *Server) skipPassword(p api.NoSudoPassword) (string, error) {
	if !s.desk.asking(p.Machine) {
		return "", errors.New("Nothing asks for the sudo password of " + p.Machine + " here.")
	}
	s.desk.answered(p.Machine)
	return "ibx didn't take the sudo password for " + p.Machine + ". A Run that needs it asks in an interactive terminal, and `ibx sudo password " + p.Machine + "` saves it.", nil
}

func (s *Server) approvalRoutes(mux *http.ServeMux) {
	mux.Handle("POST /api/approvals/approve", s.inTerminal(errListsOnly, act(s.approve)))
	mux.Handle("POST /api/approvals/password", s.inTerminal(errListsOnly, act(s.password)))
	mux.Handle("POST /api/approvals/password/skip", s.inTerminal(errListsOnly, act(s.skipPassword)))
}
