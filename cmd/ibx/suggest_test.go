package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

const tailscaleStatus = `{
  "Self": {"HostName": "sender", "DNSName": "sender.tail1234.ts.net.", "OS": "linux", "Online": true},
  "Peer": {
    "nodekey:1": {"HostName": "Big Box", "DNSName": "bigbox.tail1234.ts.net.", "OS": "linux", "Online": true},
    "nodekey:2": {"HostName": "gaming-pc", "DNSName": "gaming-pc.tail1234.ts.net.", "OS": "windows", "Online": false},
    "nodekey:3": {"HostName": "phone", "DNSName": "phone.tail1234.ts.net.", "OS": "android", "Online": true},
    "nodekey:4": {"HostName": "builder", "DNSName": "builder.tail1234.ts.net.", "OS": "linux", "Online": true}
  }
}`

func suggestions(t *testing.T, ibx string, sender *harness.Sender) string {
	t.Helper()
	exit, stdout, stderr := run(t, sender.Command(ibx, "machine", "suggest"))
	if exit != 0 {
		t.Fatalf("ibx machine suggest exited %d: %s", exit, stderr)
	}
	return stdout
}

func suggested(out string) []string {
	var names []string
	for line := range strings.Lines(out) {
		if strings.HasPrefix(line, "  ") {
			names = append(names, strings.Fields(line)[0])
		}
	}
	return names
}

func TestSuggestionsComeFromTheSSHConfigAndTailscale(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)
	config := filepath.Join(sender.Home, ".ssh", "config")
	existing, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	extra := "Include conf.d/*\n\nHost workstation builder\n  User me\n\nhost = *.lan\n  User me\n\nHost !bastion\n\nMatch host foo\n  User me\n\n"
	if err := os.WriteFile(config, []byte(extra+string(existing)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(sender.Home, ".ssh", "conf.d"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(sender.Home, ".ssh", "conf.d"), "lab", "Host lab-?? rack1\n")
	sender.InstallProgram(t, "tailscale", "#!/bin/sh\n[ \"$*\" = \"status --json\" ] || exit 2\ncat <<'JSON'\n"+tailscaleStatus+"\nJSON\n")

	out := suggestions(t, ibx, sender)
	want := []string{"bigbox", "builder", "gaming-pc", m.Name, "rack1", "workstation"}
	if got := suggested(out); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("suggested %q, want %q:\n%s", got, want, out)
	}
	for _, line := range []string{"builder  SSH config, Tailscale", "gaming-pc  Tailscale, offline", "ibx machine add NAME"} {
		if !strings.Contains(out, line) {
			t.Errorf("the suggestions don't say %q:\n%s", line, out)
		}
	}

	sender.AddMachine(t, ibx, m)
	if got := suggested(suggestions(t, ibx, sender)); len(got) != len(want)-1 || strings.Contains(strings.Join(got, " "), m.Name) {
		t.Errorf("after adding %s the suggestions are %q, want it left out", m.Name, got)
	}
}

func TestWithNoSSHConfigOrTailscaleThereIsNothingToSuggest(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	home := t.TempDir()
	env := []string{"HOME=" + home, "PATH=" + t.TempDir(), "XDG_CONFIG_HOME=" + filepath.Join(home, ".config"), "XDG_STATE_HOME=" + filepath.Join(home, ".state")}
	cmd := exec.Command(ibx, "machine", "suggest")
	cmd.Env = env
	exit, stdout, stderr := run(t, cmd)
	if exit != 0 || len(suggested(stdout)) != 0 || !strings.Contains(stdout, "ibx machine add NAME") {
		t.Errorf("exited %d with stdout %q and stderr %q, want 0, no suggestions and a pointer to adding by name", exit, stdout, stderr)
	}

	cmd = exec.Command(ibx, "machine", "add")
	cmd.Env = env
	exit, stdout, stderr = run(t, cmd)
	if exit != ibxFailure || !hasIBXPrefix(stderr) || !strings.Contains(stdout+stderr, "ibx machine add NAME") {
		t.Errorf("ibx machine add without a name exited %d with stdout %q and stderr %q, want %d and a pointer to adding by name", exit, stdout, stderr, ibxFailure)
	}
}

func TestATailscaleThatIsNotRunningLeavesTheSSHConfigSuggestions(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)
	write(t, filepath.Join(sender.Home, ".ssh"), "config", "Host workstation\n")
	sender.InstallProgram(t, "tailscale", "#!/bin/sh\necho 'failed to connect to local tailscaled' >&2\nexit 1\n")

	out := suggestions(t, ibx, sender)
	if got := suggested(out); len(got) != 1 || got[0] != "workstation" || !strings.Contains(out, "failed to connect to local tailscaled") {
		t.Errorf("suggested %q, want workstation and a note naming Tailscale's error:\n%s", got, out)
	}
}
