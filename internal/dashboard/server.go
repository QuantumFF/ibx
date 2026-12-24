package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumFF/ibx/internal/pairing"
)

const loopback = "127.0.0.1"

var errGone = errors.New("nobody may follow this stream any more")

type Options struct {
	Refresh time.Duration
	Host    string
	Port    int
	Version string
	Devices pairing.Store
	Tailnet func() (string, error)
}

const Refresh = 2 * time.Second

type Server struct {
	access   Access
	ops      Operations
	desk     *desk
	options  Options
	listener net.Listener
	http     *http.Server
	stopping context.Context
	checks   pendingChecks
	app      app
	apis     map[string]func(url.Values) (any, error)
}

func Listen(ops Operations, o Options) (*Server, error) {
	a, err := newApp(built())
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(loopback, strconv.Itoa(o.Port)))
	if err != nil {
		return nil, err
	}
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		_ = listener.Close()
		return nil, err
	}
	stopping, stop := context.WithCancel(context.Background())
	d := &desk{Operations: ops}
	s := &Server{access: newAccess(o, port), ops: d, desk: d, options: o, listener: listener, stopping: stopping, app: a}
	s.apis = map[string]func(url.Values) (any, error){
		"/api/queue":                s.queue,
		"/api/stats":                s.stats,
		"/api/pool":                 s.pool,
		"/api/runs":                 s.runs,
		"/api/run":                  s.run,
		"/api/machines/settings":    s.machineSettings,
		"/api/machines/suggestions": s.suggestions,
		"/api/approvals":            s.approvals,
		"/api/devices":              s.devices,
		"/api/projects":             s.projects,
		"/api/updates":              s.updates,
	}
	s.http = &http.Server{Handler: s.access.Guard(s.shell(), http.HandlerFunc(s.pair), s.data()), ReadHeaderTimeout: 10 * time.Second}
	s.http.RegisterOnShutdown(stop)
	return s, nil
}

func (s *Server) Address() string {
	return "http://" + s.access.local
}

func (s *Server) Serve() error {
	if err := s.http.Serve(s.listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *Server) Stop(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

func (s *Server) shell() *http.ServeMux {
	mux := http.NewServeMux()
	for _, path := range pagePaths {
		mux.HandleFunc("GET "+exactly(path), s.app.serveShell)
	}
	mux.Handle("GET /assets/", s.app.assets())
	return mux
}

func (s *Server) data() http.Handler {
	mux := http.NewServeMux()
	for path, load := range s.apis {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			v, err := load(r.URL.Query())
			answer(w, v, err)
		})
	}
	mux.HandleFunc("GET /events", s.serveEvents)
	mux.HandleFunc("GET /api/dashboard", s.dashboard)
	mux.HandleFunc("POST /api/devices/remove", act(s.removeDevice))
	mux.HandleFunc("POST /api/queue/move", act(s.moveInQueue))
	s.machineRoutes(mux)
	s.approvalRoutes(mux)
	mux.HandleFunc("GET /api/machines", func(w http.ResponseWriter, r *http.Request) {
		machines, err := s.ops.Machines()
		answer(w, machines, err)
	})
	mux.HandleFunc("GET /api/log", func(w http.ResponseWriter, r *http.Request) {
		filter, err := logFilter(r.URL.Query(), time.Now())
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
	s.updateRoutes(mux)
	mux.HandleFunc("POST /api/run/stop", act(s.stopRun))
	return mux
}

func exactly(path string) string {
	if strings.HasSuffix(path, "/") {
		return path + "{$}"
	}
	return path
}

func (s *Server) serveEvents(w http.ResponseWriter, r *http.Request) {
	target, err := url.Parse(r.URL.Query().Get("api"))
	flusher, ok := w.(http.Flusher)
	if err != nil || !ok || s.apis[target.Path] == nil {
		http.NotFound(w, r)
		return
	}
	load := s.apis[target.Path]
	w.Header().Set("Content-Type", "text/event-stream")
	tick := time.NewTicker(s.options.Refresh)
	defer tick.Stop()
	var last []byte
	said := ""
	for {
		v, err := s.loadFor(r, tick.C, func() (any, error) { return load(target.Query()) })
		if errors.Is(err, errGone) || !s.access.stillPaired(r) {
			return
		}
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
		case <-s.stopping.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Server) loadFor(r *http.Request, look <-chan time.Time, load func() (any, error)) (any, error) {
	type loaded struct {
		v   any
		err error
	}
	done := make(chan loaded, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				fmt.Fprintf(os.Stderr, "ibx: %v\n%s", p, debug.Stack())
				done <- loaded{err: fmt.Errorf("ibx failed while reading this: %v", p)}
			}
		}()
		v, err := load()
		done <- loaded{v, err}
	}()
	for {
		select {
		case l := <-done:
			return l.v, l.err
		case <-r.Context().Done():
			return nil, errGone
		case <-s.stopping.Done():
			return nil, errGone
		case <-look:
			if !s.access.stillPaired(r) {
				return nil, errGone
			}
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

func answer(w http.ResponseWriter, v any, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
