package main_test

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

func TestVersion(t *testing.T) {
	t.Parallel()

	out, err := exec.Command(harness.BuildIBX(t, "1.2.3"), "version").Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out); got != "ibx 1.2.3\n" {
		t.Errorf("got %q, want %q", got, "ibx 1.2.3\n")
	}
}

func TestUnknownCommandFails(t *testing.T) {
	t.Parallel()

	var stderr strings.Builder
	cmd := exec.Command(harness.BuildIBX(t, ""), "nonsense")
	cmd.Stderr = &stderr

	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 125 {
		t.Errorf("got %v, want exit code 125", err)
	}
	if !strings.HasPrefix(stderr.String(), "ibx: ") {
		t.Errorf("got stderr %q, want it to start with %q", stderr.String(), "ibx: ")
	}
}

func dirs(t *testing.T, version string, env ...string) string {
	t.Helper()
	sender := harness.NewSender(t)
	cmd := sender.Command(harness.BuildIBX(t, version), "dirs")
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ibx dirs: %v\n%s", err, out)
	}
	return strings.ReplaceAll(string(out), sender.Home, "~")
}

func TestDevelopmentBuildKeepsOutOfTheBashVersionsFolders(t *testing.T) {
	t.Parallel()

	want := "config ~/.config/ibx-dev\nstate ~/.local/state/ibx-dev\nmirrors .local/state/ibx-dev/mirrors\nhelpers .local/state/ibx-dev/helpers\n"
	if got := dirs(t, ""); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestReleaseBuildUsesTheIbxFolders(t *testing.T) {
	t.Parallel()

	want := "config ~/.config/ibx\nstate ~/.local/state/ibx\nmirrors .local/state/ibx/mirrors\nhelpers .local/state/ibx/helpers\n"
	if got := dirs(t, "1.2.3"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestFoldersComeFromTheEnvironment(t *testing.T) {
	t.Parallel()

	other := t.TempDir()
	got := dirs(t, "1.2.3",
		"IBX_CONFIG_DIR="+filepath.Join(other, "c"),
		"IBX_STATE_DIR="+filepath.Join(other, "s"),
		"IBX_MIRROR_DIR=/srv/mirrors",
	)
	want := "config " + other + "/c\nstate " + other + "/s\nmirrors /srv/mirrors\nhelpers .local/state/ibx/helpers\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestFoldersFollowXDG(t *testing.T) {
	t.Parallel()

	other := t.TempDir()
	got := dirs(t, "",
		"XDG_CONFIG_HOME="+filepath.Join(other, "c"),
		"XDG_STATE_HOME="+filepath.Join(other, "s"),
	)
	want := "config " + other + "/c/ibx-dev\nstate " + other + "/s/ibx-dev\nmirrors .local/state/ibx-dev/mirrors\nhelpers .local/state/ibx-dev/helpers\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
