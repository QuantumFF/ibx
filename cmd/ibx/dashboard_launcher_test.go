package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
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

func TestTheDashboardOpensABrowserWithoutATerminalOnlyWhenAskedAndNeverPairsIt(t *testing.T) {
	t.Parallel()
	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)
	o := newOpener(t)
	path := "PATH=" + o.dir + string(os.PathListSeparator) + filepath.Join(sender.Home, "..", "bin") + string(os.PathListSeparator) + os.Getenv("PATH")
	display := []string{path, "DISPLAY=:99", "WAYLAND_DISPLAY="}
	dashboard := func(env []string, args ...string) (int, string, string) {
		cmd := sender.Command(ibx, append([]string{"dashboard"}, args...)...)
		cmd.Env = append(cmd.Env, env...)
		return run(t, cmd)
	}

	sender.InstallProgram(t, "notify-send", "#!/bin/sh\necho \"$2\" > \"$HOME/notified\"\n")
	if exit, _, stderr := dashboard(display, "--open"); exit != ibxFailure || !strings.Contains(stderr, "ibx service install") {
		t.Errorf("without the service ibx dashboard exited %d with %q, want how to start it", exit, stderr)
	}
	if said, err := os.ReadFile(filepath.Join(sender.Home, "notified")); err != nil || !strings.Contains(string(said), "ibx service install") {
		t.Errorf("without the service the launcher showed %q: %v", said, err)
	}
	d := startService(t, sender, ibx)
	exit, out, stderr := dashboard(display, "--open")
	if exit != 0 || strings.Contains(out, "#") || !strings.Contains(out, "ibx dashboard") {
		t.Errorf("ibx dashboard --open exited %d and printed %q, want the plain address and how to pair\nstderr %q", exit, out, stderr)
	}
	waitUntil(t, "xdg-open to get the address", 10*time.Second, func() bool { return o.links(t) != "" })
	if got := o.links(t); got != d.root+"\n" {
		t.Errorf("ibx dashboard --open gave xdg-open %q, want %q", got, d.root+"\n")
	}

	remove(t, o.dir, "opened")
	dashboard(display)
	dashboard([]string{path, "DISPLAY=", "WAYLAND_DISPLAY="}, "--open")
	time.Sleep(time.Second)
	if got := o.links(t); got != "" {
		t.Errorf("xdg-open got %q from a plain ibx dashboard or from --open without a display, want nothing", got)
	}

	cmd := sender.Command(ibx, "dashboard")
	cmd.Env = append(cmd.Env, display...)
	if exit, output, err := harness.StartInTerminal(t, cmd).Wait(); err != nil || exit != 0 {
		t.Fatalf("ibx dashboard in a terminal exited %d: %v\n%s", exit, err, output)
	}
	waitUntil(t, "xdg-open to get the pairing link", 10*time.Second, func() bool { return pairingLink.MatchString(o.links(t)) })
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
