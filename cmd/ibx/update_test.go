package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

const fakeCurl = `#!/bin/sh
while [ $# -gt 1 ]; do
	if [ "$1" = --output ]; then out=$2; fi
	shift
done
case $1 in https://github.com/QuantumFF/ibx/releases/download/edge/*) ;; *) echo "unexpected address $1" >&2; exit 3 ;; esac
cp "$HOME/edge/${1##*/}" "$out" 2>/dev/null || { echo "curl: (22) The requested URL returned error: 404" >&2; exit 22; }
`

const fakeGH = `#!/bin/sh
echo "$*" >> "$HOME/gh-calls"
[ ! -e "$HOME/forged" ] || { echo "no matching attestations" >&2; exit 1; }
`

const fakeSystemctl = `#!/bin/sh
echo "$*" >> "$HOME/systemctl-calls"
[ ! -e "$HOME/no-systemd" ] || { echo "Failed to connect to bus" >&2; exit 1; }
units=$XDG_CONFIG_HOME/systemd/user
case "$2" in
enable) mkdir -p "$units/timers.target.wants" && ln -sf "$units/$4" "$units/timers.target.wants/$4" ;;
disable) rm -f "$units/timers.target.wants/$4" ;;
esac
`

type updating struct {
	sender  *harness.Sender
	program string
	edge    string
}

func copyProgram(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

func otherArch() string {
	if runtime.GOARCH == "arm64" {
		return "amd64"
	}
	return "arm64"
}

func newUpdating(t *testing.T, version string) *updating {
	t.Helper()
	sender := harness.NewSender(t)
	sender.InstallProgram(t, "curl", fakeCurl)
	sender.InstallProgram(t, "gh", fakeGH)
	sender.InstallProgram(t, "systemctl", fakeSystemctl)
	u := &updating{sender: sender, program: filepath.Join(sender.Home, "programs", "ibx"), edge: filepath.Join(sender.Home, "edge")}
	copyProgram(t, harness.BuildIBX(t, version), u.program)
	return u
}

func (u *updating) publish(t *testing.T, program string) {
	t.Helper()
	own := "ibx-linux-" + runtime.GOARCH
	copyProgram(t, program, filepath.Join(u.edge, own))
	write(t, u.edge, "ibx-linux-"+otherArch(), "another processor's build of "+program)
	write(t, u.edge, "ibx.sigstore.json", "{}")
	cmd := u.sender.Command("sha256sum", own, "ibx-linux-"+otherArch())
	cmd.Dir = u.edge
	sums, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	write(t, u.edge, "SHA256SUMS", string(sums))
}

func (u *updating) ibx(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return run(t, u.sender.Command(u.program, args...))
}

func (u *updating) mustIBX(t *testing.T, args ...string) string {
	t.Helper()
	exit, stdout, stderr := u.ibx(t, args...)
	if exit != 0 {
		t.Fatalf("ibx %s exited %d\nstderr %q", strings.Join(args, " "), exit, stderr)
	}
	return stdout
}

func hasLine(text, line string) bool {
	return slices.Contains(strings.Split(text, "\n"), line)
}

func (u *updating) wantVersion(t *testing.T, version string) {
	t.Helper()
	if got := u.mustIBX(t, "version"); got != "ibx "+version+"\n" {
		t.Errorf("the installed program is %q, want ibx %s", got, version)
	}
}

func (u *updating) wantNoStaging(t *testing.T) {
	t.Helper()
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(u.program), ".ibx-*")); len(left) != 0 {
		t.Errorf("the update left %v behind", left)
	}
}

func (u *updating) calls(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(u.sender.Home, name+"-calls"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

func TestAnUpdateInstallsTheNewestBuildAndGoesBack(t *testing.T) {
	t.Parallel()
	u := newUpdating(t, "1.0.0")
	u.publish(t, harness.BuildIBX(t, "1.0.1"))

	if got := u.mustIBX(t, "update"); got != "Updated ibx from 1.0.0 to 1.0.1.\n" {
		t.Errorf("ibx update printed %q", got)
	}
	u.wantVersion(t, "1.0.1")
	u.wantNoStaging(t)
	if got := u.calls(t, "gh"); !strings.Contains(got, "attestation verify") || !strings.Contains(got, "--signer-workflow QuantumFF/ibx/.github/workflows/ci.yml --source-ref refs/heads/main") {
		t.Errorf("gh got %q, want it to check who built the update", got)
	}
	if got := u.mustIBX(t, "update"); got != "This is already the newest build of ibx.\n" {
		t.Errorf("a second ibx update printed %q", got)
	}

	if got := u.mustIBX(t, "update", "rollback"); !strings.HasPrefix(got, "Went back to ibx 1.0.0.") {
		t.Errorf("ibx update rollback printed %q", got)
	}
	u.wantVersion(t, "1.0.0")
	if got := u.mustIBX(t, "update", "scheduled"); got != "" {
		t.Errorf("a scheduled update after going back printed %q, want nothing", got)
	}
	u.wantVersion(t, "1.0.0")
	if exit, _, stderr := u.ibx(t, "update", "rollback"); exit != ibxFailure || !strings.Contains(stderr, "no earlier build") {
		t.Errorf("going back twice exited %d with %q", exit, stderr)
	}

	u.publish(t, harness.BuildIBX(t, "1.0.2"))
	if got := u.mustIBX(t, "update", "scheduled"); got != "Updated ibx from 1.0.0 to 1.0.2.\n" {
		t.Errorf("a scheduled update to a newer build printed %q", got)
	}
	u.wantVersion(t, "1.0.2")
}

func TestAnUpdateByHandInstallsTheBuildThatWasLeft(t *testing.T) {
	t.Parallel()
	u := newUpdating(t, "1.0.0")
	u.publish(t, harness.BuildIBX(t, "1.0.1"))
	u.mustIBX(t, "update")
	u.mustIBX(t, "update", "rollback")
	u.mustIBX(t, "update")
	u.wantVersion(t, "1.0.1")
	if got := u.mustIBX(t, "update", "status"); strings.Contains(got, "skip") {
		t.Errorf("after installing it by hand, the status still says the build is skipped:\n%s", got)
	}
}

func TestAnUpdateAlsoReplacesTheProgramForOtherProcessors(t *testing.T) {
	t.Parallel()
	u := newUpdating(t, "1.0.0")
	beside := filepath.Join(filepath.Dir(u.program), "ibx-linux-"+otherArch())
	write(t, filepath.Dir(beside), filepath.Base(beside), "old")
	program := harness.BuildIBX(t, "1.0.1")
	u.publish(t, program)
	u.mustIBX(t, "update")
	if got, err := os.ReadFile(beside); err != nil || string(got) != "another processor's build of "+program {
		t.Errorf("the program for %s holds %q: %v", otherArch(), got, err)
	}
	u.mustIBX(t, "update", "rollback")
	if got, err := os.ReadFile(beside); err != nil || string(got) != "old" {
		t.Errorf("after going back the program for %s holds %q: %v", otherArch(), got, err)
	}
}

func TestAnUpdateWithoutGHSaysThatNothingCheckedWhoBuiltIt(t *testing.T) {
	t.Parallel()
	u := newUpdating(t, "1.0.0")
	u.publish(t, harness.BuildIBX(t, "1.0.1"))
	tools := filepath.Join(u.sender.Home, "tools")
	for _, tool := range []string{"sh", "cp"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		copyProgram(t, path, filepath.Join(tools, tool))
	}
	copyProgram(t, filepath.Join(u.sender.Home, "..", "bin", "curl"), filepath.Join(tools, "curl"))
	cmd := u.sender.Command(u.program, "update")
	cmd.Env = append(cmd.Env, "PATH="+tools)
	if exit, _, stderr := run(t, cmd); exit != 0 {
		t.Fatalf("ibx update without gh exited %d with %q", exit, stderr)
	}
	u.wantVersion(t, "1.0.1")
	if got := u.mustIBX(t, "update", "status"); !strings.Contains(got, "nothing checked who built the last update") {
		t.Errorf("the status hides that nothing checked the update:\n%s", got)
	}
	u.publish(t, harness.BuildIBX(t, "1.0.2"))
	cmd = u.sender.Command(u.program, "update")
	cmd.Env = append(cmd.Env, "PATH="+tools)
	if exit, _, stderr := run(t, cmd); exit != 0 {
		t.Fatalf("a second ibx update without gh exited %d with %q", exit, stderr)
	}
	u.mustIBX(t, "update", "rollback")
	if got := u.mustIBX(t, "update", "status"); !strings.Contains(got, "nothing checked who built the last update") {
		t.Errorf("after going back to a build that nothing checked, the status hides it:\n%s", got)
	}
}

func TestAnUpdateThatCannotBeTrustedChangesNothing(t *testing.T) {
	t.Parallel()
	own := "ibx-linux-" + runtime.GOARCH
	tests := map[string]struct {
		spoil func(t *testing.T, u *updating)
		want  string
	}{
		"nothing published":     {func(t *testing.T, u *updating) { remove(t, u.edge, "SHA256SUMS") }, "downloading SHA256SUMS"},
		"a damaged download":    {func(t *testing.T, u *updating) { write(t, u.edge, own, "damaged") }, "doesn't match its checksum"},
		"no build for this one": {func(t *testing.T, u *updating) { write(t, u.edge, "SHA256SUMS", "") }, "has no " + own},
		"a forged build":        {func(t *testing.T, u *updating) { write(t, u.sender.Home, "forged", "") }, "no matching attestations"},
		"a build that doesn't start": {func(t *testing.T, u *updating) {
			broken := filepath.Join(u.sender.Home, "broken")
			write(t, u.sender.Home, "broken", "#!/bin/sh\nexit 1\n")
			u.publish(t, broken)
		}, "doesn't start"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := newUpdating(t, "1.0.0")
			u.publish(t, harness.BuildIBX(t, "1.0.1"))
			test.spoil(t, u)
			exit, _, stderr := u.ibx(t, "update")
			if exit != ibxFailure || !strings.Contains(stderr, test.want) {
				t.Errorf("ibx update exited %d with %q, want %d and %q", exit, stderr, ibxFailure, test.want)
			}
			u.wantVersion(t, "1.0.0")
			u.wantNoStaging(t)
			if got := u.mustIBX(t, "update", "status"); !strings.Contains(got, "the last check failed: ") || !strings.Contains(got, test.want) {
				t.Errorf("the status doesn't say what went wrong:\n%s", got)
			}
			if exit, _, stderr := u.ibx(t, "update", "scheduled"); exit != 0 || !strings.Contains(stderr, test.want) {
				t.Errorf("a scheduled update exited %d with %q, want 0 and the reason", exit, stderr)
			}
		})
	}
}

func TestADevelopmentBuildDoesNotUpdateItself(t *testing.T) {
	t.Parallel()
	u := newUpdating(t, "")
	u.publish(t, harness.BuildIBX(t, "1.0.1"))
	for _, args := range [][]string{{"update"}, {"update", "rollback"}, {"update", "auto", "on"}} {
		if exit, _, stderr := u.ibx(t, args...); exit != ibxFailure || !strings.Contains(stderr, "development build") {
			t.Errorf("ibx %v exited %d with %q", args, exit, stderr)
		}
	}
	u.wantVersion(t, "dev")

	units := filepath.Join(u.sender.Home, ".config", "systemd", "user", "timers.target.wants")
	if err := os.MkdirAll(units, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, units, "ibx-update.timer", "the release's timer")
	if got := u.mustIBX(t, "update", "status"); !strings.Contains(got, "automatic updates off\n") {
		t.Errorf("a development build shows the release's timer as its own:\n%s", got)
	}
	if exit, _, _ := u.ibx(t, "update", "auto", "off"); exit != ibxFailure {
		t.Errorf("ibx update auto off exited %d in a development build", exit)
	}
	if _, err := os.Stat(filepath.Join(units, "ibx-update.timer")); err != nil {
		t.Errorf("a development build removed the release's timer: %v", err)
	}
}

func TestAnUpdateLeavesAFolderItCannotWriteToAlone(t *testing.T) {
	t.Parallel()
	if os.Getuid() == 0 {
		t.Skip("root can write to every folder")
	}
	u := newUpdating(t, "1.0.0")
	folder := filepath.Dir(u.program)
	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
	if exit, _, stderr := u.ibx(t, "update"); exit != ibxFailure || !strings.Contains(stderr, "the way you installed it") {
		t.Errorf("ibx update exited %d with %q", exit, stderr)
	}
}

func TestAutomaticUpdatesAreASystemdTimer(t *testing.T) {
	t.Parallel()
	u := newUpdating(t, "1.0.0")
	units := filepath.Join(u.sender.Home, ".config", "systemd", "user")

	u.mustIBX(t, "update", "auto", "on")
	service, err := os.ReadFile(filepath.Join(units, "ibx-update.service"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ExecStart=\"" + u.program + "\" update scheduled\n", "Environment=\"IBX_STATE_DIR=" + filepath.Join(u.sender.Home, ".local", "state", "ibx") + "\"\n"} {
		if !strings.Contains(string(service), want) {
			t.Errorf("the service lacks %q:\n%s", want, service)
		}
	}
	if got := u.calls(t, "systemctl"); got != "--user daemon-reload\n--user enable --now ibx-update.timer\n" {
		t.Errorf("systemctl got %q", got)
	}
	if got := u.mustIBX(t, "update", "status"); !strings.Contains(got, "automatic updates on\n") {
		t.Errorf("the status says:\n%s", got)
	}

	write(t, u.sender.Home, "no-systemd", "")
	if exit, _, _ := u.ibx(t, "update", "auto", "on"); exit != ibxFailure {
		t.Errorf("turning automatic updates on again without systemd exited %d", exit)
	}
	remove(t, u.sender.Home, "no-systemd")
	if got := u.mustIBX(t, "update", "status"); !strings.Contains(got, "automatic updates on\n") {
		t.Errorf("a failed second try turned automatic updates off:\n%s", got)
	}

	u.mustIBX(t, "update", "auto", "off")
	if left, _ := filepath.Glob(filepath.Join(units, "*")); len(left) != 1 || filepath.Base(left[0]) != "timers.target.wants" {
		t.Errorf("turning automatic updates off left %v", left)
	}
	if got := u.mustIBX(t, "update", "status"); !strings.Contains(got, "automatic updates off\n") {
		t.Errorf("the status says:\n%s", got)
	}

	write(t, u.sender.Home, "no-systemd", "")
	if exit, _, stderr := u.ibx(t, "update", "auto", "on"); exit != ibxFailure || !strings.Contains(stderr, "Failed to connect to bus") {
		t.Errorf("without systemd ibx update auto on exited %d with %q", exit, stderr)
	}
	if exists, _ := filepath.Glob(filepath.Join(units, "ibx-update.*")); len(exists) != 0 {
		t.Errorf("a timer that couldn't start left %v", exists)
	}
}

func TestARunKeepsTheBuildItStartedWithWhenAnUpdateReplacesIt(t *testing.T) {
	t.Parallel()
	o := newOneMachine(t)
	program := filepath.Join(o.sender.Home, "programs", "ibx")
	copyProgram(t, o.ibx, program)
	next := filepath.Join(o.sender.Home, "programs", "next")
	copyProgram(t, harness.BuildOtherIBX(t), next)
	o.machine.Exec(t, "rm -rf "+machineHelpers)
	ssh := filepath.Join(o.sender.Home, "..", "bin", "ssh")
	original, err := os.ReadFile(ssh)
	if err != nil {
		t.Fatal(err)
	}
	o.sender.InstallProgram(t, "ssh", "#!/bin/sh\n[ ! -e '"+next+"' ] || mv '"+next+"' '"+program+"'\n"+strings.TrimPrefix(string(original), "#!/bin/sh\n"))

	if exit, stdout, stderr := o.runFrom(t, program, "echo hello"); exit != 0 || stdout != "hello\n" {
		t.Fatalf("exited %d with stdout %q and stderr %q", exit, stdout, stderr)
	}
	if _, err := os.Stat(next); !os.IsNotExist(err) {
		t.Fatalf("the program wasn't replaced while the Run started: %v", err)
	}
	started := helperName(t, o.ibx)
	if got := o.helpers(t); len(got) != 1 || got[0] != started {
		t.Fatalf("the Machine has the helpers %q, want only %s, the build that started the Run", got, started)
	}
	if sum := o.machine.Exec(t, "sha256sum "+machineHelpers+"/"+started); !strings.HasPrefix("ibx-"+sum, started) {
		t.Errorf("the helper %s holds another build, with the sum %s", started, sum)
	}
}

func TestPublishingTheEdgeBuildNeverGoesBackward(t *testing.T) {
	t.Parallel()
	const older, newer = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	tests := map[string]struct {
		published, compared string
		exit                int
		want                []string
	}{
		"the first":        {"", "", 0, []string{"release view", "release create edge"}},
		"a newer commit":   {older, "ahead", 0, []string{"release view", "api", "release upload edge folder/ibx-linux-amd64", "release upload edge folder/SHA256SUMS", "release edit edge"}},
		"the same commit":  {newer, "identical", 0, []string{"release view", "api", "release upload", "release upload", "release edit"}},
		"an older rebuild": {newer, "behind", 0, []string{"release view", "api"}},
		"a failed compare": {newer, "", 1, []string{"release view", "api"}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sender := harness.NewSender(t)
			sender.InstallProgram(t, "gh", `#!/bin/sh
echo "$*" | head -n 1 >> "$HOME/gh-calls"
case "$1 $2" in
"release view") [ -n "`+test.published+`" ] && echo "`+test.published+`" ;;
"api "*) [ -n "`+test.compared+`" ] && echo "`+test.compared+`" ;;
esac
`)
			cmd := sender.Command(filepath.Join(repoRoot(t), "scripts", "publish-edge"), newer, "v1.0.0-3-gabc", "folder")
			cmd.Env = append(cmd.Env, "GITHUB_REPOSITORY=QuantumFF/ibx")
			if exit, _, stderr := run(t, cmd); exit != test.exit {
				t.Fatalf("scripts/publish-edge exited %d with %q, want %d", exit, stderr, test.exit)
			}
			data, err := os.ReadFile(filepath.Join(sender.Home, "gh-calls"))
			if err != nil {
				t.Fatal(err)
			}
			calls := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(calls) != len(test.want) {
				t.Fatalf("gh got %q, want %q", calls, test.want)
			}
			for i, want := range test.want {
				if !strings.HasPrefix(calls[i], want) {
					t.Errorf("call %d to gh is %q, want it to start with %q", i+1, calls[i], want)
				}
			}
		})
	}
}
