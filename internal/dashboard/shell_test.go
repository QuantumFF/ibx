package dashboard

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func shellOf(t *testing.T, files fstest.MapFS, path string) (int, string) {
	t.Helper()
	a, err := newApp(files)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /queue", a.serveShell)
	mux.Handle("GET /assets/", a.assets())
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w.Code, w.Body.String()
}

func TestADashboardThatWasNotBuiltSaysHowToBuildIt(t *testing.T) {
	files := fstest.MapFS{"placeholder.html": {Data: []byte("run scripts/check")}}
	if status, body := shellOf(t, files, "/queue"); status != http.StatusOK || body != "run scripts/check" {
		t.Errorf("/queue answered %d %q, want the placeholder", status, body)
	}
	if status, _ := shellOf(t, files, "/assets/index.js"); status != http.StatusNotFound {
		t.Errorf("an asset answered %d without a build, want %d", status, http.StatusNotFound)
	}
}

func TestABuiltDashboardServesItsShellAndAssets(t *testing.T) {
	files := fstest.MapFS{
		"placeholder.html":        {Data: []byte("run scripts/check")},
		"build/index.html":        {Data: []byte(`<script src="/assets/index-1.js"></script>`)},
		"build/assets/index-1.js": {Data: []byte("render()")},
	}
	if status, body := shellOf(t, files, "/queue"); status != http.StatusOK || !strings.Contains(body, "/assets/index-1.js") {
		t.Errorf("/queue answered %d %q, want the built shell", status, body)
	}
	if status, body := shellOf(t, files, "/assets/index-1.js"); status != http.StatusOK || body != "render()" {
		t.Errorf("the asset answered %d %q", status, body)
	}
}
