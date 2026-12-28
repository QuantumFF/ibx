package main_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

const serviceManager = `#!/bin/sh
echo "$*" >> "$HOME/systemctl-calls"
[ ! -e "$HOME/no-systemd" ] || { echo "Failed to connect to bus" >&2; exit 1; }
end() { [ ! -e "$HOME/service-pid" ] || kill "$(cat "$HOME/service-pid")" 2>/dev/null; rm -f "$HOME/service-pid"; }
case "$2" in
restart)
	end
	program=$(sed -n 's/^ExecStart="\(.*\)" service run$/\1/p' "$XDG_CONFIG_HOME/systemd/user/$3")
	"$program" service run >"$HOME/service-output" 2>&1 &
	echo $! > "$HOME/service-pid"
	;;
disable) end ;;
esac
`

const fakeLoginctl = `#!/bin/sh
cat "$HOME/lingers"
`

const fakeTailscale = `#!/bin/sh
case "$*" in
"status --json") cat "$HOME/tailscale-status" ;;
"serve status --json") cat "$HOME/tailscale-serves" 2>/dev/null || echo '{}' ;;
"serve --bg --https="*)
	echo "$*" >> "$HOME/tailscale-calls"
	port=${3#--https=}
	echo '{"TCP":{"'$port'":{"HTTPS":true}},"Web":{"desk.example.ts.net:'$port'":{"Handlers":{"/":{"Proxy":"'$4'"}}}}}' > "$HOME/tailscale-serves"
	;;
"serve --https="*" off")
	echo "$*" >> "$HOME/tailscale-calls"
	rm "$HOME/tailscale-serves"
	;;
*) echo "unexpected: $*" >&2; exit 1 ;;
esac
`

type kept struct {
	*updating
	port int
}

func newKept(t *testing.T) kept {
	t.Helper()
	u := newUpdating(t, "1.0.0")
	u.sender.InstallProgram(t, "systemctl", serviceManager)
	u.sender.InstallProgram(t, "loginctl", fakeLoginctl)
	u.sender.InstallProgram(t, "tailscale", fakeTailscale)
	write(t, u.sender.Home, "lingers", "no\n")
	write(t, u.sender.Home, "tailscale-status", `{"BackendState":"Running","CertDomains":["desk.example.ts.net"],"Self":{"DNSName":"desk.example.ts.net."}}`)
	t.Cleanup(func() {
		_, _, _ = run(t, u.sender.Command("systemctl", "--user", "disable", "--now", "ibx-dashboard.service"))
	})
	return kept{updating: u, port: freePort(t)}
}

func (k kept) install(t *testing.T) string {
	t.Helper()
	return k.mustIBX(t, "service", "install", "--port", fmt.Sprint(k.port))
}

func TestTheServiceRunsUntilItIsRemoved(t *testing.T) {
	t.Parallel()
	k := newKept(t)
	if got := k.mustIBX(t, "service", "status"); !hasLine(got, "installed no") || !hasLine(got, "running no") {
		t.Errorf("before installing, the status says:\n%s", got)
	}
	local := fmt.Sprintf("http://ibx.localhost:%d", k.port)
	if got := k.install(t); !strings.Contains(got, local) || !strings.Contains(got, "loginctl enable-linger") {
		t.Errorf("installing printed %q, want the address and how to keep it running after logout", got)
	}
	if got := k.calls(t, "systemctl"); got != "--user daemon-reload\n--user enable ibx-dashboard.service\n--user restart ibx-dashboard.service\n" {
		t.Errorf("systemctl got %q", got)
	}
	units := filepath.Join(k.sender.Home, ".config", "systemd", "user")
	unit, err := os.ReadFile(filepath.Join(units, "ibx-dashboard.service"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Restart=always\n", "KillMode=process\n", "WantedBy=default.target\n", "ExecStart=\"" + k.program + "\" service run\n", "Environment=\"IBX_STATE_DIR=" + filepath.Join(k.sender.Home, ".local", "state", "ibx") + "\"\n", "Environment=\"PATH="} {
		if !strings.Contains(string(unit), want) {
			t.Errorf("the unit lacks %q:\n%s", want, unit)
		}
	}
	if got := k.mustIBX(t, "service", "status"); !hasLine(got, "installed yes") || !hasLine(got, "running yes") || !hasLine(got, "this computer "+local) || !hasLine(got, "tailnet off") {
		t.Errorf("after installing, the status says:\n%s", got)
	}
	write(t, k.sender.Home, "lingers", "yes\n")
	if got := k.mustIBX(t, "service", "install"); !strings.Contains(got, local) || strings.Contains(got, "enable-linger") {
		t.Errorf("installing again printed %q, want the same port and nothing about logging out", got)
	}
	if exit, _, stderr := k.ibx(t, "service", "run"); exit != ibxFailure || stderr == "" {
		t.Errorf("a second server exited %d with %q", exit, stderr)
	}

	taken, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = taken.Close() }()
	_, busy, _ := net.SplitHostPort(taken.Addr().String())
	if exit, _, stderr := k.ibx(t, "service", "install", "--port", busy); exit != ibxFailure || !strings.Contains(stderr, fmt.Sprintf("stays on port %d", k.port)) {
		t.Errorf("moving to a port in use exited %d with %q", exit, stderr)
	}
	waitForService(t, k.sender, k.program)
	if got := k.mustIBX(t, "service", "status"); !hasLine(got, "this computer "+local) {
		t.Errorf("after a move that failed, the status says:\n%s", got)
	}

	write(t, k.sender.Home, "no-systemd", "")
	if exit, _, stderr := k.ibx(t, "service", "install", "--port", fmt.Sprint(freePort(t))); exit != ibxFailure || !strings.Contains(stderr, "Failed to connect to bus") {
		t.Errorf("changing the port without systemd exited %d with %q", exit, stderr)
	}
	remove(t, k.sender.Home, "no-systemd")
	if got := k.mustIBX(t, "service", "status"); !hasLine(got, "running yes") || !hasLine(got, "this computer "+local) {
		t.Errorf("after systemd refused the change, the status says:\n%s", got)
	}

	k.mustIBX(t, "service", "remove")
	if got := k.mustIBX(t, "service", "status"); !hasLine(got, "installed no") || !hasLine(got, "running no") {
		t.Errorf("after removing, the status says:\n%s", got)
	}
	k.mustIBX(t, "service", "remove")

	write(t, k.sender.Home, "no-systemd", "")
	if exit, _, stderr := k.ibx(t, "service", "install"); exit != ibxFailure || !strings.Contains(stderr, "Failed to connect to bus") {
		t.Errorf("without systemd installing exited %d with %q", exit, stderr)
	}
	if left, _ := filepath.Glob(filepath.Join(units, "ibx-dashboard*")); len(left) != 0 {
		t.Errorf("a service that couldn't start left %v", left)
	}
}

func TestPairingNeedsATerminalAndTheService(t *testing.T) {
	t.Parallel()
	k := newKept(t)
	if exit, _, stderr := k.ibx(t, "pair"); exit != ibxFailure || !strings.Contains(stderr, "interactive terminal") {
		t.Errorf("ibx pair without a terminal exited %d with %q", exit, stderr)
	}
	if exit, output := inPlainTerminal(t, k.sender, k.program, "pair"); exit != ibxFailure || !strings.Contains(output, "ibx service install") {
		t.Errorf("ibx pair without the service exited %d with %q", exit, output)
	}
	k.install(t)
	exit, output := inPlainTerminal(t, k.sender, k.program, "pair")
	if link := pairingLink.FindString(output); exit != 0 || !strings.HasPrefix(link, fmt.Sprintf("http://ibx.localhost:%d/pair#", k.port)) || !strings.Contains(output, "ibx service tailscale on") || strings.Contains(output, "█") {
		t.Errorf("ibx pair exited %d and printed %q, want a link for this computer and how to reach it from others", exit, output)
	}
}

func TestTailscaleServesTheDashboardOnItsOwnPort(t *testing.T) {
	t.Parallel()
	k := newKept(t)
	k.install(t)
	others := fmt.Sprintf(`{"TCP":{"%d":{"HTTPS":true}},"Web":{"desk.example.ts.net:%d":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:3773"}}}}}`, k.port, k.port)
	write(t, k.sender.Home, "tailscale-serves", others)
	if exit, _, stderr := k.ibx(t, "service", "tailscale", "on"); exit != ibxFailure || !strings.Contains(stderr, "already serves something else") {
		t.Errorf("with the port taken, turning it on exited %d with %q", exit, stderr)
	}
	remove(t, k.sender.Home, "tailscale-serves")

	address := fmt.Sprintf("https://desk.example.ts.net:%d", k.port)
	for range 2 {
		if got := k.mustIBX(t, "service", "tailscale", "on"); !strings.Contains(got, address) {
			t.Errorf("turning it on printed %q, want %s", got, address)
		}
	}
	on := fmt.Sprintf("serve --bg --https=%d http://127.0.0.1:%d\n", k.port, k.port)
	if got := k.calls(t, "tailscale"); got != on {
		t.Errorf("tailscale got %q, want %q once", got, on)
	}
	if got := k.mustIBX(t, "service", "status"); !hasLine(got, "tailnet "+address) {
		t.Errorf("the status says:\n%s", got)
	}
	if exit, output := inPlainTerminal(t, k.sender, k.program, "pair"); exit != 0 || !strings.Contains(output, address+"/pair#") || !strings.Contains(output, "█") {
		t.Errorf("ibx pair exited %d and printed %q, want a QR code and a link on the tailnet", exit, output)
	}
	if exit, _, stderr := k.ibx(t, "service", "install", "--port", fmt.Sprint(freePort(t))); exit != ibxFailure || !strings.Contains(stderr, "ibx service tailscale off") {
		t.Errorf("changing the port under the tailnet exited %d with %q", exit, stderr)
	}

	k.mustIBX(t, "service", "remove")
	if got := k.calls(t, "tailscale"); got != on+fmt.Sprintf("serve --https=%d off\n", k.port) {
		t.Errorf("after removing the service tailscale got %q", got)
	}

	write(t, k.sender.Home, "tailscale-status", `{"BackendState":"Running","Self":{"DNSName":"desk.example.ts.net."}}`)
	if exit, _, stderr := k.ibx(t, "service", "tailscale", "on"); exit != ibxFailure || !strings.Contains(stderr, "HTTPS") {
		t.Errorf("without certificates, turning it on exited %d with %q", exit, stderr)
	}
}

func TestABrowserPairsOnceAndLosesAccessWhenItIsRemoved(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	s := newSenderOnly(t)
	d := startService(t, s.sender, s.ibx)
	unpaired := chromedp.CSS("[data-unpaired]")
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page("/approvals")), chromedp.WaitVisible(unpaired)); err != nil {
		t.Fatalf("opening the dashboard before pairing: %v", err)
	}
	if said, err := chromedp.Run(ctx, chromedp.Text(unpaired)); err != nil || !strings.Contains(said, "ibx dashboard") {
		t.Errorf("a browser that isn't paired reads %q: %v", said, err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)

	link := newPairingLink(t, s.sender, s.ibx)
	if err := chromedp.Do(ctx, chromedp.EmulateViewport(1280, 900), chromedp.Navigate("about:blank"), chromedp.Navigate(link), chromedp.WaitVisible(chromedp.CSS(`#live-state[data-connection="on"]`))); err != nil {
		t.Fatalf("opening the pairing link: %v", err)
	}
	if address, err := chromedp.Run(ctx, chromedp.Evaluate[string](`location.pathname + location.hash`)); err != nil || address != "/" {
		t.Errorf("after pairing the address is %q, want / without the code: %v", address, err)
	}
	if err := chromedp.Do(ctx, chromedp.Navigate(d.page("/devices")), chromedp.WaitVisible(chromedp.CSS("[data-device]"))); err != nil {
		t.Fatalf("opening the Devices page: %v", err)
	}
	if said, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS("[data-device]"))); err != nil || !strings.Contains(said, "Chrome on Linux") || !strings.Contains(said, "This browser") {
		t.Errorf("the Devices page shows %q: %v", said, err)
	}
	checkAccessibility(t, ctx, 1280, 900)
	checkAccessibility(t, ctx, 360, 740)

	if err := chromedp.Do(ctx, chromedp.EmulateViewport(1280, 900), chromedp.Click(chromedp.CSS(`[id^="remove-"]`)), chromedp.WaitVisible(unpaired)); err != nil {
		t.Fatalf("removing this browser: %v", err)
	}
	if err := chromedp.Do(ctx, chromedp.Navigate(link), chromedp.WaitVisible(chromedp.CSS("[role=alert]"))); err != nil {
		t.Fatalf("opening the used link again: %v", err)
	}
	if said, err := chromedp.Run(ctx, chromedp.Text(chromedp.CSS("[role=alert]"))); err != nil || !strings.Contains(said, "was used already") {
		t.Errorf("a used link says %q: %v", said, err)
	}
	if err := chromedp.Do(ctx, chromedp.Navigate(newPairingLink(t, s.sender, s.ibx)), chromedp.WaitVisible(chromedp.CSS(`#live-state[data-connection="on"]`))); err != nil {
		t.Errorf("a new link opened in the tab that showed the problem: %v", err)
	}
}

func TestAnOpenPageComesBackAfterTheServiceRestarts(t *testing.T) {
	t.Parallel()
	ctx := openBrowser(t)
	k := newKept(t)
	k.install(t)
	live := func(ctx context.Context, state string) error {
		return chromedp.Do(ctx, chromedp.WaitVisible(chromedp.CSS(`#live-state[data-connection="`+state+`"]`)))
	}
	if err := chromedp.Do(ctx, chromedp.Navigate(newPairingLink(t, k.sender, k.program))); err != nil {
		t.Fatal(err)
	}
	if err := live(ctx, "on"); err != nil {
		t.Fatalf("pairing: %v", err)
	}
	if exit, _, stderr := run(t, k.sender.Command("systemctl", "--user", "disable", "--now", "ibx-dashboard.service")); exit != 0 {
		t.Fatal(stderr)
	}
	if err := live(ctx, "lost"); err != nil {
		t.Fatalf("waiting for the page to notice: %v", err)
	}
	time.Sleep(time.Second)
	k.install(t)
	if err := live(ctx, "on"); err != nil {
		t.Errorf("the page didn't come back after the service did: %v", err)
	}
}
