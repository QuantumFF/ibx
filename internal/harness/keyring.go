package harness

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const keyringDockerfile = `FROM alpine:3.22
RUN apk add --no-cache dbus gnome-keyring && adduser -D keyring
`

const busConfig = `<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN" "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:path=/shared/bus</listen>
  <auth>EXTERNAL</auth>
  <policy context="default">
    <allow user="*"/>
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>
`

const keyringStart = `set -e
mkdir -p /tmp/run && chmod 700 /tmp/run
export XDG_RUNTIME_DIR=/tmp/run DBUS_SESSION_BUS_ADDRESS=unix:path=/shared/bus
printf '%%s' "$BUS_CONFIG" > /tmp/bus.conf
dbus-daemon --config-file=/tmp/bus.conf --nofork --nopidfile &
while [ ! -S /shared/bus ]; do sleep 0.05; done
chmod 777 /shared/bus
if [ -n "$KEYRING_PASSWORD" ]; then
  printf '%%s' "$KEYRING_PASSWORD" | gnome-keyring-daemon --unlock --components=secrets
else
  gnome-keyring-daemon --start --components=secrets
fi
touch /shared/ready
exec sleep ` + "%d"

type Keyring struct {
	Name    string
	Address string
}

func StartKeyring(t testing.TB) *Keyring {
	t.Helper()
	return startKeyring(t, "keyring-password")
}

func StartLockedKeyring(t testing.TB) *Keyring {
	t.Helper()
	return startKeyring(t, "")
}

func startKeyring(t testing.TB, password string) *Keyring {
	t.Helper()
	image := keyringImage(t)
	shared := t.TempDir()
	if err := os.Chmod(shared, 0o777); err != nil {
		t.Fatal(err)
	}
	k := &Keyring{Name: "ibx-test-keyring-" + randomHex(t)}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", k.Name).Run() })
	if _, err := docker("run", "-d", "--rm", "--name", k.Name, "--label", label+"=1", "--user", "keyring",
		"--network", "none",
		"--volume", shared+":/shared",
		"--env", "BUS_CONFIG="+busConfig,
		"--env", "KEYRING_PASSWORD="+password,
		image, "sh", "-c", fmt.Sprintf(keyringStart, int(containerTimeout.Seconds()))); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(readyTimeout)
	for !fileExists(filepath.Join(shared, "ready")) {
		if time.Now().After(deadline) {
			logs, _ := docker("logs", k.Name)
			t.Fatalf("the keyring %s took over %s to start:\n%s", k.Name, readyTimeout, logs)
		}
		time.Sleep(50 * time.Millisecond)
	}
	k.Address = "unix:path=" + proxyBus(t, k.Name, shared)
	return k
}

func (s *Sender) UseKeyring(k *Keyring) {
	s.setEnv("DBUS_SESSION_BUS_ADDRESS", k.Address)
}

func (s *Sender) setEnv(name, value string) {
	for i, kv := range s.Env {
		if strings.HasPrefix(kv, name+"=") {
			s.Env[i] = name + "=" + value
			return
		}
	}
	s.Env = append(s.Env, name+"="+value)
}

func (k *Keyring) Exec(t testing.TB, script string) string {
	t.Helper()
	out, err := docker("exec", k.Name, "sh", "-c", script)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func proxyBus(t testing.TB, container, shared string) string {
	t.Helper()
	probe := filepath.Join(shared, "probe")
	if err := os.WriteFile(probe, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := docker("exec", container, "stat", "-c", "%u", "/shared/probe")
	if err != nil {
		t.Fatal(err)
	}
	containerUID := strings.TrimSpace(out)
	if _, err := docker("exec", "--user", "root", container, "sh", "-c",
		"getent passwd "+containerUID+" >/dev/null || adduser -D -H -u "+containerUID+" ibx-test"); err != nil {
		t.Fatal(err)
	}
	uid := hex.EncodeToString([]byte(containerUID))
	path := filepath.Join(t.TempDir(), "bus")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go relayBus(client, filepath.Join(shared, "bus"), uid)
		}
	}()
	return path
}

func relayBus(client net.Conn, bus, uid string) {
	defer func() { _ = client.Close() }()
	server, err := net.Dial("unix", bus)
	if err != nil {
		return
	}
	defer func() { _ = server.Close() }()
	var wg sync.WaitGroup
	wg.Go(func() {
		_, _ = io.Copy(client, server)
		_ = client.Close()
	})
	in := bufio.NewReader(client)
	if err := relayAuth(in, server, uid); err == nil {
		_, _ = io.Copy(server, in)
	}
	_ = server.Close()
	wg.Wait()
}

func relayAuth(in *bufio.Reader, server io.Writer, uid string) error {
	nul, err := in.ReadByte()
	if err != nil {
		return err
	}
	if _, err := server.Write([]byte{nul}); err != nil {
		return err
	}
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return err
		}
		if strings.HasPrefix(line, "AUTH EXTERNAL ") {
			line = "AUTH EXTERNAL " + uid + "\r\n"
		}
		if _, err := io.WriteString(server, line); err != nil {
			return err
		}
		if strings.HasPrefix(line, "BEGIN") {
			return nil
		}
	}
}

var keyringImageBuild struct {
	once sync.Once
	tag  string
	err  error
}

func keyringImage(t testing.TB) string {
	t.Helper()
	machineImage(t)
	keyringImageBuild.once.Do(func() {
		sum := sha256.Sum256([]byte(keyringDockerfile))
		keyringImageBuild.tag = "ibx-test-keyring:" + hex.EncodeToString(sum[:6])
		if _, err := docker("image", "inspect", keyringImageBuild.tag); err == nil {
			return
		}
		build := exec.Command("docker", "build", "--quiet", "--tag", keyringImageBuild.tag, "-")
		build.Stdin = strings.NewReader(keyringDockerfile)
		if out, err := build.CombinedOutput(); err != nil {
			keyringImageBuild.err = fmt.Errorf("docker build of the keyring image: %v\n%s", err, out)
		}
	})
	if keyringImageBuild.err != nil {
		t.Fatal(keyringImageBuild.err)
	}
	return keyringImageBuild.tag
}
