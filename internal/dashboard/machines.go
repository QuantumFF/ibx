package dashboard

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/machine"
)

const (
	machinesPath = "/machines"
	formLimit    = 64 << 10
	settingField = "setting."
	wasField     = "was."
)

type addView struct {
	Give         bool
	Check        *machine.Report
	Approvable   bool
	Confirm      *removal
	Suggestions  machine.Suggestions
	SuggestError string
}

type removal struct {
	Name   string
	Forget bool
}

func loadMachines(ops Operations, _ url.Values) (any, error) {
	return ops.MachineSettings()
}

func loadAddMachine(ops Operations, _ url.Values) (any, error) {
	v := &addView{Give: gives(ops)}
	suggestions, err := ops.SuggestMachines()
	if err != nil {
		v.SuggestError = err.Error()
	}
	v.Suggestions = suggestions
	return v, nil
}

type pendingChecks struct {
	mu      sync.Mutex
	reports map[string]machine.Report
}

func (p *pendingChecks) put(r machine.Report) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.reports == nil {
		p.reports = map[string]machine.Report{}
	}
	p.reports[r.Name] = r
}

func (p *pendingChecks) take(name string) (machine.Report, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r, ok := p.reports[name]
	delete(p.reports, name)
	return r, ok
}

func (s *Server) manageMachine(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, formLimit)
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	still, _ := loadAddMachine(s.ops, nil)
	v := still.(*addView)
	name := strings.TrimSpace(r.PostForm.Get("machine"))
	confirmed := r.PostForm.Get("confirmed") == "yes"
	var text string
	var err error
	switch action := r.PostForm.Get("action"); action {
	case "settings":
		changes := changedSettings(r.PostForm)
		if len(changes) == 0 {
			text = "Nothing changed for " + name + "."
			break
		}
		if _, err = s.ops.ChangeMachine(name, changes...); err == nil {
			text = "Saved the settings of " + name + "."
		}
	case "pause", "resume":
		if _, err = s.ops.ChangeMachine(name, helper.SettingChange{Name: "paused", Value: fmt.Sprint(action == "pause")}); err == nil {
			text = map[string]string{"pause": "Paused ", "resume": "Resumed "}[action] + name + "."
		}
	case "check":
		err = s.checkMachine(v, name)
	case "add":
		if !s.desk.give {
			http.Error(w, refusedWithoutTerminal("add Machines", "ibx machine add NAME"), http.StatusForbidden)
			return
		}
		text, err = s.addMachine(name)
	case "decline":
		if report, ok := s.checks.take(name); ok {
			s.ops.DeclineMachine(report)
		}
		text = "Nothing installed; " + name + " is not in the Pool."
	case "remove", "forget":
		forget := action == "forget"
		if !confirmed {
			v.Confirm = &removal{Name: name, Forget: forget}
			break
		}
		if err = s.ops.RemoveMachine(name, forget); err == nil && forget {
			text = "Took " + name + " out of the Pool; its Mirrors and helper stay on it."
		} else if err == nil {
			text = "Removed " + name + " with its Mirrors and helper."
		}
	default:
		http.Error(w, fmt.Sprintf("the Machines page has no action %q", action), http.StatusBadRequest)
		return
	}
	var n *notice
	status := http.StatusOK
	switch {
	case err != nil:
		n, status = &notice{Text: strings.TrimSpace(text + " " + err.Error()), Problem: true}, http.StatusUnprocessableEntity
	case text != "":
		n = said(text)
	}
	s.show(w, s.page(machinesPath), nil, v, n, status)
}

func (s *Server) checkMachine(v *addView, name string) error {
	report, err := s.ops.CheckMachine(name)
	if err != nil {
		return err
	}
	v.Check = &report
	if err := report.Ready(); err != nil {
		s.ops.DeclineMachine(report)
		return err
	}
	if !s.desk.give {
		s.ops.DeclineMachine(report)
		return nil
	}
	s.checks.put(report)
	v.Approvable = true
	return nil
}

func (s *Server) addMachine(name string) (string, error) {
	report, ok := s.checks.take(name)
	if !ok {
		return "", fmt.Errorf("ibx has no check of %s waiting for approval; check it again", name)
	}
	result, err := s.ops.AddMachine(report)
	var text string
	if result.Command != "" {
		text = fmt.Sprintf("Test command `%s` on %s printed: %s.", result.Command, name, result.Output)
	}
	if err != nil {
		return text, err
	}
	return strings.TrimSpace(text + " Added " + name + " to the Pool."), nil
}

func changedSettings(form map[string][]string) []helper.SettingChange {
	var changes []helper.SettingChange
	for _, name := range helper.SettingNames() {
		values, sent := form[settingField+name]
		if !sent || len(values) == 0 {
			continue
		}
		was := form[wasField+name]
		if len(was) > 0 && was[0] == values[0] {
			continue
		}
		changes = append(changes, helper.SettingChange{Name: name, Value: values[0]})
	}
	return changes
}

func join(s []string) string {
	return strings.Join(s, ", ")
}
