package dashboard

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"strconv"
	"time"

	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/runlog"
)

//go:embed web
var web embed.FS

type page struct {
	Path  string
	Title string
	file  string
	load  func(Operations) (any, error)
	tmpl  *template.Template
}

type view struct {
	Page   *page
	Pages  []*page
	Data   any
	Notice *notice
}

type notice struct {
	Text    string
	Problem bool
}

func newPages() ([]*page, error) {
	pages := []*page{
		{Path: "/", Title: "Pool", file: "pool.html", load: loadPool},
		{Path: "/projects/", Title: "Projects", file: "projects.html", load: loadProjects},
	}
	funcs := template.FuncMap{"when": when, "took": took, "exit": exit}
	for _, p := range pages {
		t, err := template.New("layout.html").Funcs(funcs).ParseFS(web, "web/layout.html", "web/"+p.file)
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

func (p *page) render(ops Operations, pages []*page, block string) ([]byte, error) {
	data, err := p.load(ops)
	if err != nil {
		return nil, err
	}
	return p.execute(view{Page: p, Pages: pages, Data: data}, block)
}

func (p *page) execute(v view, block string) ([]byte, error) {
	var b bytes.Buffer
	err := p.tmpl.ExecuteTemplate(&b, block, v)
	return b.Bytes(), err
}

type poolView struct {
	Machines   []run.MachineStatus
	Queue      []run.Queued
	QueueError string
	Recent     []runlog.Entry
}

const recentRuns = 10

func loadPool(ops Operations) (any, error) {
	machines, err := ops.Machines()
	if err != nil {
		return nil, err
	}
	v := poolView{Machines: machines}
	if v.Queue, err = ops.Queue(); err != nil {
		v.QueueError = err.Error()
	}
	entries, err := ops.Log(runlog.Filter{Kind: runlog.KindRun, Limit: recentRuns})
	if err != nil {
		return nil, err
	}
	for i := len(entries) - 1; i >= 0; i-- {
		v.Recent = append(v.Recent, entries[i])
	}
	return v, nil
}

func when(t time.Time) string {
	return t.Local().Format("2006-01-02 15:04:05")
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
