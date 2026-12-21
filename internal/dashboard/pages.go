package dashboard

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"net/url"
	"strconv"
	"time"

	"github.com/QuantumFF/ibx/internal/runlog"
)

//go:embed web
var web embed.FS

type page struct {
	Path   string
	Title  string
	Group  string
	Icon   string
	Lede   string
	Parent string
	Hidden bool
	App    bool
	file   string
	load   func(Operations, url.Values) (any, error)
	still  func(Operations, url.Values) (any, error)
	tools  func(Operations, url.Values) (any, error)
	tmpl   *template.Template
}

type view struct {
	Page   *page
	Pages  []*page
	Query  url.Values
	Data   any
	Still  any
	Tools  any
	Notice *notice
}

type navGroup struct {
	Name  string
	Pages []*page
}

func (v view) Groups() []navGroup {
	var groups []navGroup
	for _, p := range v.Pages {
		if p.Hidden {
			continue
		}
		if n := len(groups); n == 0 || groups[n-1].Name != p.Group {
			groups = append(groups, navGroup{Name: p.Group})
		}
		g := &groups[len(groups)-1]
		g.Pages = append(g.Pages, p)
	}
	return groups
}

func (v view) ParentPage() *page {
	for _, p := range v.Pages {
		if p.Path == v.Page.Parent {
			return p
		}
	}
	return nil
}

type notice struct {
	Text    string
	Problem bool
}

func said(text string) *notice {
	return &notice{Text: text}
}

func problem(err error) *notice {
	return &notice{Text: err.Error(), Problem: true}
}

func newPages() ([]*page, error) {
	pages := []*page{
		{Path: "/", Title: "Pool", Group: "Now", Icon: "layout-dashboard", Lede: "What every Machine is doing, what waits, and how Runs went.", file: "pool.html", load: loadPool, tools: poolControls},
		{Path: "/queue", Title: "Queue", Group: "Now", Icon: "list-ordered", Lede: "Runs waiting for a Machine with room, in the order each Machine takes them.", App: true},
		{Path: approvalsPath, Title: "Approvals", Group: "Now", Icon: "shield-check", Lede: "sudo commands and Project settings that wait for a person. Runs that need them wait too.", file: "approvals.html", load: loadApprovals},
		{Path: "/runs", Title: "Runs", Group: "History", Icon: "history", Lede: "Every Run in the log on this computer, newest first.", file: "runs.html", load: searchRuns, still: runsControls},
		{Path: "/run", Title: "Run", Group: "History", Icon: "terminal", Lede: "One Run's command, output and timing.", Parent: "/runs", Hidden: true, file: "run.html", load: loadRun},
		{Path: "/machines", Title: "Machines", Group: "Setup", Icon: "server", Lede: "Add, Pause and remove Machines, and change their settings.", App: true},
		{Path: machinesPath, Title: "Add and remove Machines", Group: "Setup", Icon: "server", Lede: "Add a Machine to the Pool, or remove one.", Parent: "/machines", Hidden: true, file: "machines.html", load: loadMachines, still: loadAddMachine},
		{Path: projectsPath, Title: "Projects", Group: "Setup", Icon: "folder-git-2", Lede: "Each Project's Checkouts, permissions, Project Secrets and settings.", file: "projects.html", load: loadProjects, still: loadProjects},
	}
	funcs := template.FuncMap{
		"when": when, "took": took, "exit": exit, "join": join,
		"ago": ago, "span": span, "size": size, "clock": clock, "signed": signed, "hint": newHint, "phases": phaseNames,
	}
	for _, p := range pages {
		if p.App {
			continue
		}
		t, err := template.New("layout.html").Funcs(funcs).ParseFS(web, "web/layout.html", "web/parts.html", "web/"+p.file)
		if err != nil {
			return nil, err
		}
		p.tmpl = t
	}
	return pages, nil
}

func static() fs.FS {
	sub, err := fs.Sub(web, "web/static")
	if err != nil {
		panic(err)
	}
	return sub
}

func (p *page) live(ops Operations, query url.Values) ([]byte, error) {
	data, err := p.load(ops, query)
	if err != nil {
		return nil, err
	}
	return p.execute("live", view{Page: p, Query: query, Data: data})
}

func (p *page) execute(block string, v view) ([]byte, error) {
	var b bytes.Buffer
	err := p.tmpl.ExecuteTemplate(&b, block, v)
	return b.Bytes(), err
}

const recentRuns = 10

type hint struct {
	ID   string
	Name string
	Text string
}

func newHint(id, name, text string) hint {
	return hint{ID: id, Name: name, Text: text}
}

func when(t time.Time) string {
	return t.Local().Format("2006-01-02 15:04:05")
}

func clock(t time.Time) string {
	return t.Local().Format("15:04")
}

func took(e runlog.Entry) string {
	return e.Duration().Round(100 * time.Millisecond).String()
}

func exit(e runlog.Entry) string {
	if e.ExitCode == nil {
		return "no exit code"
	}
	return "exit code " + strconv.Itoa(*e.ExitCode)
}

func ago(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	since := time.Since(t)
	switch {
	case since < time.Minute:
		return "under a minute ago"
	case since < time.Hour:
		return strconv.Itoa(int(since/time.Minute)) + " min ago"
	case since < 48*time.Hour:
		return strconv.Itoa(int(since/time.Hour)) + " h ago"
	}
	return strconv.Itoa(int(since/(24*time.Hour))) + " days ago"
}

func span(d time.Duration) string {
	switch {
	case d <= 0:
		return "0 s"
	case d < 10*time.Second:
		return strconv.FormatFloat(d.Seconds(), 'f', 1, 64) + " s"
	case d < time.Minute:
		return strconv.Itoa(int(d.Round(time.Second)/time.Second)) + " s"
	case d < time.Hour:
		d = d.Round(time.Second)
		return strconv.Itoa(int(d/time.Minute)) + " min " + strconv.Itoa(int(d%time.Minute/time.Second)) + " s"
	case d < 48*time.Hour:
		d = d.Round(time.Minute)
		return strconv.Itoa(int(d/time.Hour)) + " h " + strconv.Itoa(int(d%time.Hour/time.Minute)) + " min"
	}
	return strconv.Itoa(int(d/(24*time.Hour))) + " days"
}

func size(bytes uint64) string {
	if bytes < 1<<30 {
		return strconv.FormatUint(bytes>>20, 10) + " MiB"
	}
	return strconv.FormatFloat(float64(bytes)/(1<<30), 'f', 1, 64) + " GiB"
}

func signed(n int) string {
	switch {
	case n > 0:
		return "+" + strconv.Itoa(n)
	case n < 0:
		return "−" + strconv.Itoa(-n)
	}
	return "±0"
}
