package main_test

import (
	"bufio"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

type opener struct {
	dir    string
	opened string
}

func newOpener(t *testing.T) opener {
	t.Helper()
	dir := t.TempDir()
	o := opener{dir: dir, opened: filepath.Join(dir, "opened")}
	script := "#!/bin/sh\nprintf '%s\\n' \"$1\" >> '" + o.opened + "'\n"
	if err := os.WriteFile(filepath.Join(dir, "xdg-open"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return o
}

func (o opener) links(t *testing.T) string {
	t.Helper()
	got, err := os.ReadFile(o.opened)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func startDashboardWithoutTerminal(t *testing.T, sender *harness.Sender, ibx string, env []string, args ...string) string {
	t.Helper()
	cmd := sender.Command(ibx, append([]string{"dashboard"}, args...)...)
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	first, err := bufio.NewReader(out).ReadString('\n')
	link := regexp.MustCompile(`http://\S+`).FindString(first)
	if err != nil || link == "" {
		t.Fatalf("ibx dashboard %v printed %q, want a link: %v", args, first, err)
	}
	return link
}

func TestTheDashboardOpensABrowserWithoutATerminalOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)
	o := newOpener(t)
	path := "PATH=" + o.dir + string(os.PathListSeparator) + os.Getenv("PATH")
	display := []string{path, "DISPLAY=:99", "WAYLAND_DISPLAY="}

	link := startDashboardWithoutTerminal(t, sender, ibx, display, "--open")
	waitUntil(t, "xdg-open to get the link", 10*time.Second, func() bool { return o.links(t) != "" })
	if got := o.links(t); got != link+"\n" {
		t.Errorf("ibx dashboard --open gave xdg-open %q, want %q", got, link+"\n")
	}

	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	resp, err := c.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	u, _ := url.Parse(link)
	root := u.Scheme + "://" + u.Host
	req, _ := http.NewRequest(http.MethodPost, root+"/api/approvals/approve", strings.NewReader(`{"id":"sudo-0123456789ab","answer":"y"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", root)
	resp, err = c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	refusal, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(refusal), "started without an interactive terminal") || !strings.Contains(string(refusal), "ibx approve NAME") {
		t.Errorf("a dashboard opened with --open and no terminal answered an approval with %d %q, want %d and how to approve in a terminal", resp.StatusCode, refusal, http.StatusForbidden)
	}

	if err := os.Remove(o.opened); err != nil {
		t.Fatal(err)
	}
	startDashboardWithoutTerminal(t, sender, ibx, display)
	startDashboardWithoutTerminal(t, sender, ibx, []string{path, "DISPLAY=", "WAYLAND_DISPLAY="}, "--open")
	time.Sleep(2 * time.Second)
	if got := o.links(t); got != "" {
		t.Errorf("xdg-open got %q from a plain ibx dashboard or from --open without a display, want nothing", got)
	}
}

type desktopEntry struct {
	path   string
	values map[string]string
}

func readDesktopEntry(t *testing.T, path string) desktopEntry {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading the launcher entry: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
	if lines[0] != "[Desktop Entry]" {
		t.Fatalf("%s starts with %q, want [Desktop Entry]", path, lines[0])
	}
	values := map[string]string{}
	for _, line := range lines[1:] {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("%s has the line %q, want KEY=VALUE", path, line)
		}
		values[key] = value
	}
	if validate, err := exec.LookPath("desktop-file-validate"); err == nil {
		if out, err := exec.Command(validate, path).CombinedOutput(); err != nil || len(out) > 0 {
			t.Errorf("desktop-file-validate %s: %v\n%s", path, err, out)
		}
	}
	return desktopEntry{path: path, values: values}
}

func TestTheDashboardInstallsAndRemovesALauncherForEachBuild(t *testing.T) {
	t.Parallel()
	sender := harness.NewSender(t)
	data := filepath.Join(sender.Home, "data")
	sender.Env = append(sender.Env, "XDG_DATA_HOME="+data)
	applications := filepath.Join(data, "applications")
	builds := []struct {
		ibx, file, name string
	}{
		{harness.BuildIBX(t, "1.2.3"), "ibx-dashboard.desktop", "ibx dashboard"},
		{harness.BuildIBX(t, ""), "ibx-dev-dashboard.desktop", "ibx dashboard (development build)"},
	}

	for _, b := range builds {
		exit, stdout, stderr := run(t, sender.Command(b.ibx, "dashboard", "--install-launcher"))
		entryPath := filepath.Join(applications, b.file)
		if exit != 0 || !strings.Contains(stdout, entryPath) {
			t.Fatalf("ibx dashboard --install-launcher exited %d and printed %q, want it to name %s\nstderr %q", exit, stdout, entryPath, stderr)
		}
		entry := readDesktopEntry(t, entryPath)
		want := map[string]string{
			"Type":     "Application",
			"Name":     b.name,
			"Exec":     b.ibx + " dashboard --open",
			"Terminal": "false",
		}
		for key, value := range want {
			if entry.values[key] != value {
				t.Errorf("%s has %s=%q, want %q", entryPath, key, entry.values[key], value)
			}
		}
		icon := entry.values["Icon"]
		if !filepath.IsAbs(icon) || filepath.Dir(icon) != applications || !strings.Contains(stdout, icon) {
			t.Errorf("%s has Icon=%q and ibx printed %q, want an absolute path beside the entry that ibx names", entryPath, icon, stdout)
		}
		if svg, err := os.ReadFile(icon); err != nil || !strings.Contains(string(svg), "<svg") {
			t.Errorf("the icon %s holds %q, want an SVG: %v", icon, svg, err)
		}
	}

	release := readDesktopEntry(t, filepath.Join(applications, builds[0].file))
	exit, stdout, stderr := run(t, sender.Command(builds[1].ibx, "dashboard", "--remove-launcher"))
	devEntry := filepath.Join(applications, builds[1].file)
	if exit != 0 || !strings.Contains(stdout, devEntry) {
		t.Fatalf("ibx dashboard --remove-launcher exited %d and printed %q, want it to name %s\nstderr %q", exit, stdout, devEntry, stderr)
	}
	left, err := os.ReadDir(applications)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range left {
		names = append(names, e.Name())
	}
	if want := []string{builds[0].file, filepath.Base(release.values["Icon"])}; strings.Join(names, " ") != strings.Join(want, " ") {
		t.Errorf("after the development build removed its launcher, %s holds %v, want only the release's %v", applications, names, want)
	}
	if exit, _, stderr := run(t, sender.Command(builds[1].ibx, "dashboard", "--remove-launcher")); exit != 0 {
		t.Errorf("removing a launcher that is already gone exited %d\nstderr %q", exit, stderr)
	}
}
