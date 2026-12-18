package dashboard

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/QuantumFF/ibx/internal/approval"
	"github.com/QuantumFF/ibx/internal/sudo"
)

var errListsOnly = errors.New("this dashboard started without an interactive terminal, so it only lists what waits. A person approves by starting `ibx dashboard` in an interactive terminal, or with `ibx approve NAME` in one")

type notice struct {
	Text  string
	Alert bool
}

type desk struct {
	Operations
	give      bool
	mu        sync.Mutex
	notice    *notice
	passwords []sudo.PasswordStep
}

type approvalsView struct {
	Give      bool
	Notice    *notice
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

func loadApprovals(ops Operations) (any, error) {
	requests, err := ops.Approvals()
	if err != nil {
		return nil, err
	}
	v := approvalsView{}
	if d, ok := ops.(*desk); ok {
		d.mu.Lock()
		v.Give, v.Notice, v.Passwords = d.give, d.notice, slices.Clone(d.passwords)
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

func (d *desk) say(text string, alert bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.notice = &notice{Text: text, Alert: alert}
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

func (d *desk) approve(w http.ResponseWriter, r *http.Request) {
	if !d.give {
		http.Error(w, errListsOnly.Error(), http.StatusForbidden)
		return
	}
	granted, err := d.Approve(r.PathValue("id"), r.PostFormValue("answer"))
	switch {
	case err != nil:
		d.say("Not approved: "+err.Error(), true)
	case granted.Machine == "":
		d.say("Approved: "+granted.Summary+".", false)
	default:
		d.followUp(granted)
	}
	http.Redirect(w, r, "/approvals/", http.StatusSeeOther)
}

func (d *desk) followUp(granted approval.Request) {
	next, err := d.AfterApproval(granted.Machine)
	text := "Approved: " + granted.Summary + "."
	switch {
	case err != nil:
		d.say(text+" "+err.Error(), true)
		return
	case next.Ask != nil:
		d.ask(*next.Ask)
		text += " Type the sudo password below."
	case next.Said != "":
		text += " " + next.Said
	}
	d.say(text, false)
}

func (d *desk) password(w http.ResponseWriter, r *http.Request) {
	if !d.give {
		http.Error(w, errListsOnly.Error(), http.StatusForbidden)
		return
	}
	machine := r.PathValue("machine")
	if !d.asking(machine) {
		http.Error(w, "Nothing asks for the sudo password of "+machine+" here.", http.StatusNotFound)
		return
	}
	if r.PostFormValue("action") == "skip" {
		d.answered(machine)
		d.say("ibx didn't take the sudo password for "+machine+". A Run that needs it asks in an interactive terminal, and `ibx sudo password "+machine+"` saves it.", false)
		http.Redirect(w, r, "/approvals/", http.StatusSeeOther)
		return
	}
	said, worked, err := d.KeepSudoPassword(machine, r.PostFormValue("password"), r.PostFormValue("save") == "yes")
	switch {
	case err != nil:
		d.say(err.Error(), true)
	case !worked:
		d.say(said, true)
	default:
		d.answered(machine)
		d.say(said, false)
	}
	http.Redirect(w, r, "/approvals/", http.StatusSeeOther)
}

func (s *Server) approvalRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /approvals/password/{machine}", s.desk.password)
	mux.HandleFunc("POST /approvals/{id}", s.desk.approve)
}
