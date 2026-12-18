package harness_test

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/harness"
)

func TestSenderReachesEachMachineOverSSH(t *testing.T) {
	t.Parallel()

	machines := harness.StartMachines(t, 2)
	sender := harness.NewSender(t, machines...)

	for _, m := range machines {
		out, err := sender.Command("ssh", m.Name, "whoami && hostname && echo sent > note").CombinedOutput()
		if err != nil {
			t.Fatalf("ssh %s: %v\n%s", m.Name, err, out)
		}
		lines := strings.Fields(string(out))
		if len(lines) != 2 || lines[0] != harness.User || lines[1] != m.Name {
			t.Errorf("ssh %s printed %q, want user %q on host %q", m.Name, out, harness.User, m.Name)
		}
		if got := m.Exec(t, "cat ~/note"); got != "sent\n" {
			t.Errorf("the Machine's ~/note holds %q, want %q", got, "sent\n")
		}
	}
}

func TestCutMachineIsUnreachableUntilRestored(t *testing.T) {
	t.Parallel()

	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)

	m.Cut(t)
	if out, err := sender.Command("ssh", "-o", "ConnectTimeout=2", m.Name, "true").CombinedOutput(); err == nil {
		t.Fatalf("ssh reached a cut Machine\n%s", out)
	}
	m.Restore(t)
	if out, err := sender.Command("ssh", "-o", "ConnectTimeout=5", m.Name, "true").CombinedOutput(); err != nil {
		t.Fatalf("ssh after restore: %v\n%s", err, out)
	}
}

func TestPausedMachineIsUnreachableUntilResumed(t *testing.T) {
	t.Parallel()

	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)

	m.Pause(t)
	if out, err := sender.Command("ssh", "-o", "ConnectTimeout=2", m.Name, "true").CombinedOutput(); err == nil {
		t.Fatalf("ssh reached a paused Machine\n%s", out)
	}
	m.Resume(t)
	if out, err := sender.Command("ssh", "-o", "ConnectTimeout=5", m.Name, "true").CombinedOutput(); err != nil {
		t.Fatalf("ssh after resume: %v\n%s", err, out)
	}
}

func TestMachinesStartWhenThePortsDockerPicksNextAreTaken(t *testing.T) {
	t.Parallel()

	first := harness.StartMachines(t, 1)[0]
	port, err := strconv.Atoi(first.Port)
	if err != nil {
		t.Fatal(err)
	}
	for next := port + 1; next <= port+takenPorts; next++ {
		listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", next))
		if err != nil {
			continue
		}
		t.Cleanup(func() { _ = listener.Close() })
	}

	machines := harness.StartMachines(t, 4)
	sender := harness.NewSender(t, machines...)
	for _, m := range machines {
		if out, err := sender.Command("ssh", m.Name, "true").CombinedOutput(); err != nil {
			t.Fatalf("ssh %s: %v\n%s", m.Name, err, out)
		}
	}
}

const takenPorts = 4
