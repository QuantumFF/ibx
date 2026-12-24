package dashboard

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed all:app/dist
var dist embed.FS

func built() fs.FS {
	sub, err := fs.Sub(dist, "app/dist")
	if err != nil {
		panic(err)
	}
	return sub
}

var pagePaths = []string{"/", "/queue", "/approvals", "/runs", "/run", "/machines", "/projects", "/updates", "/devices", "/pair"}

type app struct {
	shell []byte
	files fs.FS
}

func newApp(dist fs.FS) (app, error) {
	built, err := fs.Sub(dist, "build")
	if err != nil {
		return app{}, err
	}
	if shell, err := fs.ReadFile(built, "index.html"); err == nil {
		return app{shell: shell, files: built}, nil
	}
	shell, err := fs.ReadFile(dist, "placeholder.html")
	return app{shell: shell}, err
}

func (a app) serveShell(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(a.shell)
}

func (a app) assets() http.Handler {
	if a.files == nil {
		return http.NotFoundHandler()
	}
	return http.FileServerFS(a.files)
}
