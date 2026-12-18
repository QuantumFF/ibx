package harness

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	User             = "ibx"
	containerTimeout = 30 * time.Minute
	readyTimeout     = 30 * time.Second
	label            = "ibx.test"
	publishAttempts  = 20
	portTaken        = "address already in use"
)

const dockerfile = `FROM alpine:3.22
RUN apk add --no-cache openssh-server rsync bash git iptables busybox-extras sudo \
 && sed -i "s/^AllowTcpForwarding no/AllowTcpForwarding yes/" /etc/ssh/sshd_config \
 && ssh-keygen -A \
 && adduser -D -s /bin/bash ` + User + ` \
 && echo '` + User + `:*' | chpasswd -e \
 && mkdir -m 700 /home/` + User + `/.ssh \
 && chown ` + User + `: /home/` + User + `/.ssh
`

type Machine struct {
	Name    string
	Host    string
	Port    string
	KeyPath string
}

func StartMachines(t testing.TB, n int) []*Machine {
	t.Helper()
	image := machineImage(t)
	key := newKey(t)
	machines := make([]*Machine, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range machines {
		machines[i] = &Machine{Name: "ibx-test-" + randomHex(t), Host: "127.0.0.1", KeyPath: key}
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", machines[i].Name).Run() })
		wg.Go(func() { errs[i] = machines[i].start(image) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	return machines
}

func (m *Machine) start(image string) error {
	public, err := os.ReadFile(m.KeyPath + ".pub")
	if err != nil {
		return err
	}
	authorize := fmt.Sprintf(`printf '%%s\n' "$AUTHORIZED_KEY" > /home/%[1]s/.ssh/authorized_keys && chown %[1]s: /home/%[1]s/.ssh/authorized_keys && exec timeout %[2]d /usr/sbin/sshd -D -e`, User, int(containerTimeout.Seconds()))
	run := []string{"run", "-d", "--rm",
		"--name", m.Name, "--hostname", m.Name,
		"--label", label + "=1",
		"--cap-add", "NET_ADMIN",
		"--publish", "127.0.0.1::22",
		"--env", "AUTHORIZED_KEY=" + strings.TrimSpace(string(public)),
		image, "sh", "-c", authorize}
	for attempt := 1; ; attempt++ {
		out, err := docker(run...)
		if err == nil {
			break
		}
		if !strings.Contains(out, portTaken) || attempt == publishAttempts {
			return err
		}
		_, _ = docker("rm", "-f", m.Name)
	}
	address, err := docker("port", m.Name, "22/tcp")
	if err != nil {
		return err
	}
	_, port, ok := strings.Cut(strings.Fields(address)[0], "127.0.0.1:")
	if !ok {
		return fmt.Errorf("docker port %s: unexpected address %q", m.Name, address)
	}
	m.Port = port
	return m.waitForSSH()
}

func (m *Machine) waitForSSH() error {
	config, err := os.CreateTemp("", "ibx-ssh-config-")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(config.Name()) }()
	if _, err := config.WriteString(m.sshConfig()); err != nil {
		return err
	}
	if err := config.Close(); err != nil {
		return err
	}
	deadline := time.Now().Add(readyTimeout)
	for {
		out, err := exec.Command("ssh", "-F", config.Name(), "-o", "ConnectTimeout=2", m.Name, "true").CombinedOutput()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			logs, _ := docker("logs", m.Name)
			return fmt.Errorf("machine %s took over %s to accept SSH: %v\n%s\ncontainer log:\n%s", m.Name, readyTimeout, err, out, logs)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (m *Machine) sshConfig() string {
	return fmt.Sprintf(`Host %s
  HostName %s
  Port %s
  User %s
  IdentityFile %s
  IdentitiesOnly yes
  StrictHostKeyChecking no
  UserKnownHostsFile /dev/null
  LogLevel ERROR
`, m.Name, m.Host, m.Port, User, m.KeyPath)
}

func (m *Machine) Cut(t testing.TB) {
	t.Helper()
	m.firewall(t, "-I")
}

func (m *Machine) Restore(t testing.TB) {
	t.Helper()
	m.firewall(t, "-D")
}

func (m *Machine) firewall(t testing.TB, action string) {
	t.Helper()
	script := fmt.Sprintf("iptables %[1]s INPUT -i eth0 -j DROP && iptables %[1]s OUTPUT -o eth0 -j DROP", action)
	if _, err := docker("exec", m.Name, "sh", "-c", script); err != nil {
		t.Fatal(err)
	}
}

func (m *Machine) DropConnections(t testing.TB) {
	t.Helper()
	if _, err := docker("exec", m.Name, "sh", "-c", "pkill -KILL sshd-session || true"); err != nil {
		t.Fatal(err)
	}
}

func (m *Machine) Remove(t testing.TB) {
	t.Helper()
	if _, err := docker("rm", "-f", m.Name); err != nil {
		t.Fatal(err)
	}
}

func (m *Machine) Pause(t testing.TB) {
	t.Helper()
	if _, err := docker("pause", m.Name); err != nil {
		t.Fatal(err)
	}
}

func (m *Machine) Resume(t testing.TB) {
	t.Helper()
	if _, err := docker("unpause", m.Name); err != nil {
		t.Fatal(err)
	}
}

func (m *Machine) Logins(t testing.TB) int {
	t.Helper()
	logs, err := docker("logs", m.Name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(logs, "Accepted publickey for "+User)
}

func (m *Machine) Exec(t testing.TB, script string) string {
	t.Helper()
	out, err := docker("exec", "--user", User, m.Name, "bash", "-c", script)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (m *Machine) ExecAsRoot(t testing.TB, script string) string {
	t.Helper()
	out, err := docker("exec", m.Name, "bash", "-c", script)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (m *Machine) RequireSudoPassword(t testing.TB, password string) {
	t.Helper()
	cmd := exec.Command("docker", "exec", "-i", m.Name, "sh", "-c", "chpasswd && echo '"+User+" ALL=(ALL) ALL' > /etc/sudoers.d/"+User+" && chmod 440 /etc/sudoers.d/"+User)
	cmd.Stdin = strings.NewReader(User + ":" + password + "\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("setting the sudo password on %s: %v\n%s", m.Name, err, out)
	}
}

func (m *Machine) FilesContaining(t testing.TB, secret string) []string {
	t.Helper()
	search := `pattern=$(cat)
for dir in /*; do case $dir in /proc|/sys|/dev|/usr) continue;; esac; grep -r -l -s -F -e "$pattern" "$dir"; done
find /usr -type f -newer /etc/hostname -exec grep -l -s -F -e "$pattern" {} +
exit 0`
	cmd := exec.Command("docker", "exec", "-i", m.Name, "sh", "-c", search)
	cmd.Stdin = strings.NewReader(secret)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || stderr.Len() > 0 {
		t.Fatalf("searching %s for a secret: %v %s", m.Name, err, stderr.String())
	}
	return strings.Fields(string(out))
}

func (m *Machine) AllowSudoWithoutPassword(t testing.TB) {
	t.Helper()
	m.ExecAsRoot(t, "echo '"+User+" ALL=(ALL) NOPASSWD: ALL' > /etc/sudoers.d/"+User+" && chmod 440 /etc/sudoers.d/"+User)
}

var image struct {
	once sync.Once
	tag  string
	err  error
}

func machineImage(t testing.TB) string {
	t.Helper()
	image.once.Do(func() {
		if _, err := exec.LookPath("docker"); err != nil {
			image.err = fmt.Errorf("container tests need Docker, and no docker command is on PATH; install Docker and start it")
			return
		}
		if _, err := docker("version", "--format", "{{.Server.Version}}"); err != nil {
			image.err = fmt.Errorf("container tests need a running Docker daemon, and docker can't reach one; start Docker or check that this user may use it\n%v", err)
			return
		}
		sum := sha256.Sum256([]byte(dockerfile))
		image.tag = "ibx-test-machine:" + hex.EncodeToString(sum[:6])
		if _, err := docker("image", "inspect", image.tag); err == nil {
			return
		}
		build := exec.Command("docker", "build", "--quiet", "--tag", image.tag, "-")
		build.Stdin = strings.NewReader(dockerfile)
		if out, err := build.CombinedOutput(); err != nil {
			image.err = fmt.Errorf("docker build of the Machine image: %v\n%s", err, out)
		}
	})
	if image.err != nil {
		t.Fatal(image.err)
	}
	return image.tag
}

func newKey(t testing.TB) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "id_ed25519")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "ibx-test", "-f", path).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	return path
}

func docker(args ...string) (string, error) {
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out), nil
}

func randomHex(t testing.TB) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
