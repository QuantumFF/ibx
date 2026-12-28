package dashboard_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/dashboard/api"
)

const phone = "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Mobile Safari/537.36"

func (s session) request(t *testing.T, method, path, body string, header http.Header) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, s.root+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for name, values := range header {
		req.Header[name] = values
	}
	if host := header.Get("Host"); host != "" {
		req.Host = host
	}
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func listed(t *testing.T, s session) []api.Device {
	t.Helper()
	var devices []api.Device
	if err := json.Unmarshal([]byte(s.page(t, "/api/devices")), &devices); err != nil {
		t.Fatal(err)
	}
	return devices
}

func TestABrowserThatIsNotPairedGetsTheAppAndNoData(t *testing.T) {
	s := serveWith(t, pool{})
	v := s.visitor(t)
	for _, path := range []string{"/", "/pair", "/approvals"} {
		if resp := v.request(t, http.MethodGet, path, "", http.Header{"Sec-Fetch-Site": {"cross-site"}}); resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
			t.Errorf("%s opened from another site answered %d, want the app", path, resp.StatusCode)
		}
	}
	for _, path := range []string{"/api/dashboard", "/api/machines", "/api/devices", "/api/nothing", "/events?api=/api/approvals", "/elsewhere"} {
		if status, body := v.get(t, path); status != http.StatusUnauthorized || !strings.Contains(body, "`ibx dashboard`") {
			t.Errorf("%s answered %d %q, want %d and how to pair", path, status, body, http.StatusUnauthorized)
		}
	}
	if status, _ := v.act(t, "/api/approvals/approve", api.Approve{ID: "sudo-1", Answer: "y"}); status != http.StatusUnauthorized {
		t.Errorf("approving answered %d, want %d", status, http.StatusUnauthorized)
	}
	if status, body := v.act(t, "/api/pair", api.Pair{Code: "made-up"}); status != http.StatusConflict || !strings.Contains(body, "was used already") {
		t.Errorf("a made-up code answered %d %q", status, body)
	}
	if status, _ := v.get(t, "/api/dashboard"); status != http.StatusUnauthorized {
		t.Errorf("after a made-up code the browser gets %d", status)
	}
}

func TestPairingGivesACookieThatScriptsAndOtherSitesCannotUse(t *testing.T) {
	s := serveWith(t, pool{})
	v := s.visitor(t)
	resp := v.request(t, http.MethodPost, "/api/pair", `{"code":"`+s.code(t)+`"}`, http.Header{"Origin": {v.root}, "User-Agent": {phone}})
	cookies := resp.Cookies()
	if resp.StatusCode != http.StatusOK || len(cookies) != 1 {
		t.Fatalf("pairing answered %d with the cookies %v", resp.StatusCode, cookies)
	}
	if c := cookies[0]; !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Secure || c.MaxAge <= 0 {
		t.Errorf("the cookie is %v", c)
	}
	devices := listed(t, v)
	var own api.Dashboard
	if err := json.Unmarshal([]byte(v.page(t, "/api/dashboard")), &own); err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].Name != "Chrome on Android" || devices[0].ID != own.Device || own.Version != "1.2.3" {
		t.Errorf("the devices are %+v and the browser is %+v", devices, own)
	}
}

func TestRequestsFromAnotherOriginAreRefused(t *testing.T) {
	s := serveWith(t, pool{})
	v := s.paired(t)
	_, port, _ := strings.Cut(strings.TrimPrefix(v.root, "http://"), ":")
	for name, header := range map[string]http.Header{
		"another Origin":   {"Origin": {"http://evil.example"}},
		"another site":     {"Sec-Fetch-Site": {"cross-site"}},
		"a sibling port":   {"Sec-Fetch-Site": {"same-site"}},
		"another Host":     {"Host": {"evil.example"}},
		"another port":     {"Origin": {"http://127.0.0.1:1"}},
		"a loopback name":  {"Host": {"localhost:" + port}},
		"the bare address": {"Host": {"127.0.0.1:" + port}},
	} {
		if resp := v.request(t, http.MethodGet, "/api/machines", "", header); resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s answered %d, want %d", name, resp.StatusCode, http.StatusForbidden)
		}
	}
	if resp := v.request(t, http.MethodGet, "/", "", http.Header{"Host": {"evil.example"}}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("the app at another Host answered %d, want %d", resp.StatusCode, http.StatusForbidden)
	}
	for _, path := range []string{"/api/devices/remove", "/api/pair"} {
		if resp := v.request(t, http.MethodPost, path, "{}", nil); resp.StatusCode != http.StatusForbidden {
			t.Errorf("POST %s without an Origin answered %d, want %d", path, resp.StatusCode, http.StatusForbidden)
		}
	}
	if resp := v.request(t, http.MethodGet, "/api/machines", "", http.Header{"Origin": {v.root}, "Sec-Fetch-Site": {"same-origin"}}); resp.StatusCode != http.StatusOK {
		t.Errorf("a same-origin request answered %d, want 200", resp.StatusCode)
	}
}

func TestTheTailnetNameWorksOnlyWhileItIsOn(t *testing.T) {
	s := serveWith(t, pool{})
	const name, origin = "desk.example.ts.net:7430", "https://desk.example.ts.net:7430"
	v := s.visitor(t)
	pair := func() *http.Response {
		return v.request(t, http.MethodPost, "/api/pair", `{"code":"`+s.code(t)+`"}`, http.Header{"Host": {name}, "Origin": {origin}})
	}
	if resp := pair(); resp.StatusCode != http.StatusForbidden {
		t.Errorf("with the tailnet off, pairing there answered %d, want %d", resp.StatusCode, http.StatusForbidden)
	}
	*s.tailnet = name
	unpaired := v.request(t, http.MethodGet, "/api/dashboard", "", http.Header{"Host": {name}})
	if said, err := io.ReadAll(unpaired.Body); err != nil || unpaired.StatusCode != http.StatusUnauthorized || !strings.Contains(string(said), "`ibx pair`") {
		t.Errorf("on the tailnet a browser that isn't paired gets %d %q, want %d and the command that pairs it there: %v", unpaired.StatusCode, said, http.StatusUnauthorized, err)
	}
	resp := pair()
	if c := resp.Cookies(); resp.StatusCode != http.StatusOK || len(c) != 1 || !c[0].Secure {
		t.Errorf("with the tailnet on, pairing there answered %d with the cookies %v, want a Secure one", resp.StatusCode, c)
	}
	if resp := v.request(t, http.MethodPost, "/api/pair", "{}", http.Header{"Host": {name}, "Origin": {"http://" + name}}); resp.StatusCode != http.StatusForbidden {
		t.Errorf("a page without HTTPS answered %d, want %d", resp.StatusCode, http.StatusForbidden)
	}
}

func TestRemovingADeviceEndsItsStreamsAndLocksItOut(t *testing.T) {
	s := serveWith(t, pool{})
	lost, kept := s.paired(t), s.paired(t)
	streamed := lost.request(t, http.MethodGet, "/events?api=/api/queue", "", nil)
	var own api.Dashboard
	if err := json.Unmarshal([]byte(lost.page(t, "/api/dashboard")), &own); err != nil {
		t.Fatal(err)
	}
	if status, body := kept.act(t, "/api/devices/remove", api.RemoveDevice{ID: own.Device}); status != http.StatusOK || !strings.Contains(body, "Removed ") {
		t.Fatalf("removing the device answered %d %q", status, body)
	}
	buffer := make([]byte, 1024)
	for {
		if _, err := streamed.Body.Read(buffer); err != nil {
			break
		}
	}
	if status, _ := lost.get(t, "/api/machines"); status != http.StatusUnauthorized {
		t.Errorf("the removed device gets %d, want %d", status, http.StatusUnauthorized)
	}
	if devices := listed(t, kept); len(devices) != 1 {
		t.Errorf("the devices are %+v, want only the one that is left", devices)
	}
}

func TestPairingAgainKeepsOneDevice(t *testing.T) {
	s := serveWith(t, pool{})
	v := s.paired(t)
	if status, _ := v.act(t, "/api/pair", api.Pair{Code: s.code(t)}); status != http.StatusOK {
		t.Fatalf("pairing again answered %d", status)
	}
	if devices := listed(t, v); len(devices) != 1 {
		t.Errorf("after pairing twice the devices are %+v", devices)
	}
	root, _ := url.Parse(v.root)
	jar, _ := cookiejar.New(nil)
	jar.SetCookies(root, []*http.Cookie{{Name: "ibx-dashboard-" + root.Port(), Value: ""}})
	if status, _ := (session{client: &http.Client{Jar: jar, Transport: onLoopback}, root: v.root}).get(t, "/api/machines"); status != http.StatusUnauthorized {
		t.Errorf("an empty cookie answered %d", status)
	}
}
