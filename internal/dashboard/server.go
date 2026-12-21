package dashboard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Options struct {
	Refresh    time.Duration
	Linger     time.Duration
	FirstVisit time.Duration
	Approve    bool
}

var Defaults = Options{Refresh: 2 * time.Second, Linger: 5 * time.Second, FirstVisit: 10 * time.Minute}

type Server struct {
	access   Access
	ops      Operations
	desk     *desk
	options  Options
	pages    []*page
	listener net.Listener
	http     *http.Server
	presence chan int
	stopped  chan struct{}
	mu       sync.Mutex
	open     int
	checks   pendingChecks
	app      app
	apis     map[string]func(url.Values) (any, error)
}

func Listen(ops Operations, o Options) (*Server, error) {
	pages, err := newPages()
	if err != nil {
		return nil, err
	}
	a, err := newApp(built())
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		_ = listener.Close()
		return nil, err
	}
	access, err := newAccess(host, port)
	if err != nil {
		_ = listener.Close()
		return nil, err
	}
	d := &desk{Operations: ops, give: o.Approve}
	s := &Server{access: access, ops: d, desk: d, options: o, pages: pages, listener: listener, presence: make(chan int), stopped: make(chan struct{}), app: a}
	s.apis = map[string]func(url.Values) (any, error){"/api/queue": s.queue, "/api/machines/settings": s.machineSettings}
	s.http = &http.Server{Handler: access.Guard(s.routes()), ReadHeaderTimeout: 10 * time.Second}
	return s, nil
}

func (s *Server) Link() string {
	return s.access.Link("/")
}

func (s *Server) Close() error {
	return s.http.Close()
}

func (s *Server) Serve() error {
	defer close(s.stopped)
	served := make(chan error, 1)
	go func() { served <- s.http.Serve(s.listener) }()
	idle := time.NewTimer(s.options.FirstVisit)
	defer idle.Stop()
	for {
		select {
		case err := <-served:
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		case open := <-s.presence:
			idle.Stop()
			if open == 0 {
				idle.Reset(s.options.Linger)
			}
		case <-idle.C:
			return s.Close()
		}
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	for _, p := range s.pages {
		if p.App {
			mux.HandleFunc("GET "+exactly(p.Path), s.app.serveShell)
			continue
		}
		mux.HandleFunc("GET "+exactly(p.Path), func(w http.ResponseWriter, r *http.Request) {
			s.servePage(w, r, p)
		})
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static())))
	mux.Handle("GET /assets/", s.app.assets())
	for path, load := range s.apis {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			v, err := load(r.URL.Query())
			answer(w, v, err)
		})
	}
	mux.HandleFunc("GET /events", s.serveEvents)
	mux.HandleFunc("POST "+machinesPath, s.manageMachine)
	mux.HandleFunc("POST /api/queue/move", act(s.moveInQueue))
	mux.HandleFunc("POST /api/machines/settings", act(s.changeSettings))
	mux.HandleFunc("POST /api/machines/pause", act(s.pause))
	s.approvalRoutes(mux)
	mux.HandleFunc("GET /api/machines", func(w http.ResponseWriter, r *http.Request) {
		machines, err := s.ops.Machines()
		answer(w, machines, err)
	})
	mux.HandleFunc("GET /api/log", func(w http.ResponseWriter, r *http.Request) {
		filter, err := logFilter(r.URL.Query(), recentRuns, time.Now())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		entries, err := s.ops.Log(filter)
		answer(w, entries, err)
	})
	mux.HandleFunc("GET /api/output", func(w http.ResponseWriter, r *http.Request) {
		output, err := s.ops.Output(r.URL.Query().Get("id"), 0)
		answer(w, output, err)
	})
	s.projectRoutes(mux)
	mux.HandleFunc("POST /run/stop", s.stopRun)
	return mux
}

func exactly(path string) string {
	if strings.HasSuffix(path, "/") {
		return path + "{$}"
	}
	return path
}

const noticeParameter = "notice"

func (s *Server) servePage(w http.ResponseWriter, r *http.Request, p *page) {
	query := r.URL.Query()
	var n *notice
	if text := query.Get(noticeParameter); text != "" {
		n = said(text)
	}
	s.show(w, p, query, nil, n, http.StatusOK)
}

func (s *Server) show(w http.ResponseWriter, p *page, query url.Values, still any, n *notice, status int) {
	v := view{Page: p, Pages: s.pages, Query: query, Still: still, Notice: n}
	var err error
	v.Data, err = p.load(s.ops, query)
	if err == nil && still == nil && p.still != nil {
		v.Still, err = p.still(s.ops, query)
	}
	if err == nil && p.tools != nil {
		v.Tools, err = p.tools(s.ops, query)
	}
	var body []byte
	if err == nil {
		body, err = p.execute("layout.html", v)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (s *Server) done(w http.ResponseWriter, r *http.Request, path string, query url.Values, text string) {
	if query == nil {
		query = url.Values{}
	}
	query.Set(noticeParameter, text)
	http.Redirect(w, r, path+"?"+query.Encode(), http.StatusSeeOther)
}

func (s *Server) page(path string) *page {
	for _, p := range s.pages {
		if p.Path == path {
			return p
		}
	}
	return nil
}

func (s *Server) serveEvents(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("api") {
		s.streamAPI(w, r)
		return
	}
	p := s.page(r.URL.Query().Get("page"))
	query, err := url.ParseQuery(r.URL.Query().Get("query"))
	flusher, ok := w.(http.Flusher)
	if p == nil || p.App || !ok || err != nil {
		http.NotFound(w, r)
		return
	}
	s.arrive()
	defer s.leave()
	w.Header().Set("Content-Type", "text/event-stream")
	tick := time.NewTicker(s.options.Refresh)
	defer tick.Stop()
	var last []byte
	for {
		live, err := p.live(s.ops, query)
		if err != nil {
			live = []byte(fmt.Sprintf("<p role=\"alert\">ibx couldn't read the Pool: %s</p>", template.HTMLEscapeString(err.Error())))
		}
		if !bytes.Equal(live, last) {
			if err := sendEvent(w, "live", live); err != nil {
				return
			}
			flusher.Flush()
			last = live
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Server) streamAPI(w http.ResponseWriter, r *http.Request) {
	target, err := url.Parse(r.URL.Query().Get("api"))
	flusher, ok := w.(http.Flusher)
	if err != nil || !ok || s.apis[target.Path] == nil {
		http.NotFound(w, r)
		return
	}
	load := s.apis[target.Path]
	s.arrive()
	defer s.leave()
	w.Header().Set("Content-Type", "text/event-stream")
	tick := time.NewTicker(s.options.Refresh)
	defer tick.Stop()
	var last []byte
	said := ""
	for {
		v, err := load(target.Query())
		data, marshalled := json.Marshal(v)
		if marshalled == nil && !bytes.Equal(data, last) {
			if sendEvent(w, "data", data) != nil {
				return
			}
			last = data
		}
		problem := ""
		if err != nil {
			problem = err.Error()
		}
		if problem != said {
			if sendEvent(w, "problem", []byte(problem)) != nil {
				return
			}
			said = problem
		}
		flusher.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
	}
}

func sendEvent(w http.ResponseWriter, name string, data []byte) error {
	var b bytes.Buffer
	b.WriteString("event: " + name + "\n")
	if len(data) == 0 {
		b.WriteString("data: \n")
	}
	for line := range bytes.Lines(data) {
		b.WriteString("data: ")
		b.Write(bytes.TrimRight(line, "\r\n"))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	_, err := w.Write(b.Bytes())
	return err
}

func (s *Server) arrive() {
	s.count(1)
}

func (s *Server) leave() {
	s.count(-1)
}

func (s *Server) count(change int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open += change
	select {
	case s.presence <- s.open:
	case <-s.stopped:
	}
}

func answer(w http.ResponseWriter, v any, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
