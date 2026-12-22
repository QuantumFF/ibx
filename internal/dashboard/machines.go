package dashboard

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumFF/ibx/internal/dashboard/api"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/machine"
)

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

func (s *Server) machineRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/machines/settings", act(s.changeSettings))
	mux.HandleFunc("POST /api/machines/pause", act(s.pause))
	mux.HandleFunc("POST /api/machines/check", ask(s.checkMachine))
	mux.Handle("POST /api/machines/add", s.inTerminal(errors.New(refusedWithoutTerminal("add Machines", "ibx machine add NAME")), act(s.addMachine)))
	mux.HandleFunc("POST /api/machines/decline", act(s.declineMachine))
	mux.HandleFunc("POST /api/machines/remove", act(s.removeMachine))
}

func (s *Server) suggestions(url.Values) (any, error) {
	found, err := s.ops.SuggestMachines()
	v := api.Suggestions{Machines: []api.Suggestion{}, Notes: append([]string{}, found.Notes...)}
	if err != nil {
		v.Problem = "ibx couldn't look for Machines to suggest: " + err.Error()
	}
	for _, m := range found.Machines {
		v.Machines = append(v.Machines, api.Suggestion{Name: m.Name, From: append([]string{}, m.From...), Offline: m.Offline})
	}
	return v, nil
}

func (s *Server) checkMachine(r api.NamedMachine) (api.MachineCheck, error) {
	name := strings.TrimSpace(r.Machine)
	report, err := s.ops.CheckMachine(name)
	if err != nil {
		return api.MachineCheck{}, err
	}
	v := checkJSON(report)
	if err := report.Ready(); err != nil {
		s.ops.DeclineMachine(report)
		v.Problem = err.Error()
		return v, nil
	}
	if !s.options.Approve {
		s.ops.DeclineMachine(report)
		return v, nil
	}
	s.checks.put(report)
	v.Approvable = true
	return v, nil
}

func checkJSON(r machine.Report) api.MachineCheck {
	v := api.MachineCheck{
		Machine: r.Name, System: r.System, Tools: make([]api.Tool, len(r.Tools)),
		DiskFree: r.Disk.Free, DiskTotal: r.Disk.Total, MemoryFree: r.Memory.Available, MemoryAll: r.Memory.Total,
	}
	for i, t := range r.Tools {
		v.Tools[i] = api.Tool{Name: t.Name, Found: t.Found}
	}
	if len(r.Problems) == 0 {
		i := r.Install()
		v.Install = &api.Install{Helper: i.Helper, Size: i.Size, Present: i.Present, Mirrors: i.Mirrors, Records: i.Records}
	}
	return v
}

func (s *Server) addMachine(r api.NamedMachine) (string, error) {
	report, ok := s.checks.take(r.Machine)
	if !ok {
		return "", fmt.Errorf("ibx has no check of %s waiting for approval; check it again", r.Machine)
	}
	result, err := s.ops.AddMachine(report)
	var text string
	if result.Command != "" {
		text = fmt.Sprintf("Test command `%s` on %s printed: %s. ", result.Command, r.Machine, result.Output)
	}
	if err != nil {
		return "", errors.New(text + err.Error())
	}
	return text + "Added " + r.Machine + " to the Pool.", nil
}

func (s *Server) declineMachine(r api.NamedMachine) (string, error) {
	if report, ok := s.checks.take(r.Machine); ok {
		s.ops.DeclineMachine(report)
	}
	return "Nothing installed; " + r.Machine + " is not in the Pool.", nil
}

func (s *Server) removeMachine(r api.RemoveMachine) (string, error) {
	if err := s.ops.RemoveMachine(r.Machine, r.Forget); err != nil {
		return "", err
	}
	if r.Forget {
		return "Took " + r.Machine + " out of the Pool; its Mirrors and helper stay on it.", nil
	}
	return "Removed " + r.Machine + " with its Mirrors and helper.", nil
}

func (s *Server) machineSettings(url.Values) (any, error) {
	configured, err := s.ops.MachineSettings()
	list := make([]api.MachineSettings, 0, len(configured))
	for _, c := range configured {
		m := api.MachineSettings{Name: c.Name, Sender: c.Sender, Unchangeable: c.Unchangeable, Settings: []api.Setting{}}
		if c.Unchangeable == "" {
			m.Paused = c.Settings.Paused
			for _, v := range c.Settings.Values() {
				m.Settings = append(m.Settings, api.Setting{Name: v.Name, Value: v.Value, Choices: append([]string{}, v.Choices...), Hint: v.Hint})
			}
		}
		list = append(list, m)
	}
	return list, err
}

func (s *Server) changeSettings(c api.ChangeSettings) (string, error) {
	var changes []helper.SettingChange
	for _, f := range c.Settings {
		if f.Value != f.Was {
			changes = append(changes, helper.SettingChange{Name: f.Name, Value: f.Value})
		}
	}
	if len(changes) == 0 {
		return "Nothing changed for " + c.Machine + ".", nil
	}
	if _, err := s.ops.ChangeMachine(c.Machine, changes...); err != nil {
		return "", err
	}
	return "Saved the settings of " + c.Machine + ".", nil
}

func (s *Server) pause(p api.Pause) (string, error) {
	if _, err := s.ops.ChangeMachine(p.Machine, helper.SettingChange{Name: "paused", Value: strconv.FormatBool(p.Paused)}); err != nil {
		return "", err
	}
	if p.Paused {
		return "Paused " + p.Machine + ".", nil
	}
	return "Resumed " + p.Machine + ".", nil
}
