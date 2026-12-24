package harness

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/session"
)

type Sender struct {
	Name       string
	Home       string
	Env        []string
	bin        string
	realSSH    string
	config     string
	inputLimit int
	sshOptions []string
	silence    string
	broken     string
}

func NewSender(t testing.TB, machines ...*Machine) *Sender {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	t.Cleanup(func() { stopProcessesWithHome(t, home) })
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{filepath.Join(home, ".ssh"), bin} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	var config strings.Builder
	for _, m := range machines {
		config.WriteString(m.sshConfig())
	}
	configPath := filepath.Join(home, ".ssh", "config")
	if err := os.WriteFile(configPath, []byte(config.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	gitconfig := "[user]\n\tname = ibx test\n\temail = test@ibx.invalid\n[init]\n\tdefaultBranch = main\n"
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(gitconfig), 0o600); err != nil {
		t.Fatal(err)
	}

	realSSH, err := exec.LookPath("ssh")
	if err != nil {
		t.Fatalf("container tests need an ssh client on PATH: %v", err)
	}
	name, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	s := &Sender{Name: name, Home: home, bin: bin, realSSH: realSSH, config: configPath}
	s.writeSSH(t)

	env := []string{
		"HOME=" + home,
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_STATE_HOME=" + filepath.Join(home, ".local", "state"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"DBUS_SESSION_BUS_ADDRESS=unix:path=" + filepath.Join(root, "no-keyring", "bus"),
	}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !overridden(env, name) && !strings.HasPrefix(name, "IBX_") && !slices.Contains(session.Variables(), name) && name != "SSH_AUTH_SOCK" {
			env = append(env, kv)
		}
	}
	s.Env = env
	return s
}

func (s *Sender) LimitSSHInput(t testing.TB, bytes int) {
	t.Helper()
	s.inputLimit = bytes
	s.writeSSH(t)
}

func (s *Sender) NoticeCutsWithin(t testing.TB, d time.Duration) {
	t.Helper()
	seconds := max(1, int(d.Seconds()))
	s.sshOptions = []string{
		"-o", fmt.Sprintf("ConnectTimeout=%d", seconds),
		"-o", "ServerAliveInterval=1",
		"-o", fmt.Sprintf("ServerAliveCountMax=%d", seconds),
	}
	s.writeSSH(t)
}

func (s *Sender) SilenceCopies(t testing.TB) {
	t.Helper()
	s.silenceCopies(t, "")
}

func (s *Sender) SilenceCopiesTo(t testing.TB, m *Machine) {
	t.Helper()
	s.silenceCopies(t, shellQuote(" "+m.Name+" ")+"*")
}

func (s *Sender) silenceCopies(t testing.TB, to string) {
	t.Helper()
	fifo := filepath.Join(s.bin, "silence")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	s.silence = fmt.Sprintf("case \" $* \" in *%s\" helper hold \"*) exec 0<>%s ;; esac\n", to, shellQuote(fifo))
	s.writeSSH(t)
}

func (s *Sender) RestoreCopies(t testing.TB) {
	t.Helper()
	s.silence, s.broken = "", ""
	s.writeSSH(t)
}

func (s *Sender) BreakCopies(t testing.TB, m *Machine, times int) {
	t.Helper()
	left := filepath.Join(s.bin, "copies-to-break")
	if err := os.WriteFile(left, []byte(strings.Repeat("x\n", times)), 0o600); err != nil {
		t.Fatal(err)
	}
	s.broken = fmt.Sprintf("case \" $* \" in *%s*\" helper hold \"*) if [ -s %s ]; then sed -i 1d %[2]s; exit 255; fi ;; esac\n", shellQuote(" "+m.Name+" "), shellQuote(left))
	s.writeSSH(t)
}

func (s *Sender) writeSSH(t testing.TB) {
	t.Helper()
	ssh := "exec " + shellQuote(s.realSSH) + " -F " + shellQuote(s.config)
	for _, option := range s.sshOptions {
		ssh += " " + shellQuote(option)
	}
	ssh += " \"$@\"\n"
	wrapper := "#!/bin/sh\n" + ssh
	if s.inputLimit > 0 {
		wrapper = fmt.Sprintf("#!/bin/sh\nhead -c %d | %s", s.inputLimit, ssh)
	}
	if s.silence != "" {
		wrapper = "#!/bin/sh\n" + s.silence + ssh
	}
	wrapper = strings.Replace(wrapper, "#!/bin/sh\n", "#!/bin/sh\n"+s.broken, 1)
	if err := os.WriteFile(filepath.Join(s.bin, "ssh"), []byte(wrapper), 0o700); err != nil {
		t.Fatal(err)
	}
}

func (s *Sender) Command(name string, args ...string) *exec.Cmd {
	if own := filepath.Join(s.bin, name); !strings.Contains(name, "/") && fileExists(own) {
		name = own
	}
	cmd := exec.Command(name, args...)
	cmd.Env = s.Env
	cmd.Dir = s.Home
	return cmd
}

func overridden(env []string, name string) bool {
	for _, kv := range env {
		if strings.HasPrefix(kv, name+"=") {
			return true
		}
	}
	return false
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (s *Sender) NewCheckout(t testing.TB, files map[string]string) string {
	t.Helper()
	root := filepath.Join(s.Home, "src", "project-"+randomHex(t))
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	s.Git(t, root, "init", "--quiet")
	s.Git(t, root, "add", "--all")
	s.Git(t, root, "commit", "--quiet", "--allow-empty", "--message", "start")
	return root
}

func (s *Sender) Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	cmd := s.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func (s *Sender) AddMachine(t testing.TB, ibx string, m *Machine) {
	t.Helper()
	s.Pause(t, ibx)
	term := StartInTerminal(t, s.Command(ibx, "machine", "add", m.Name))
	term.WaitFor(t, "[y/N]")
	term.Type(t, "y\n")
	exit, output, err := term.Wait()
	if err != nil || exit != 0 {
		t.Fatalf("ibx machine add %s exited %d: %v\n%s", m.Name, exit, err, output)
	}
}

func (s *Sender) InstallProgram(t testing.TB, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(s.bin, name), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func (s *Sender) Pause(t testing.TB, ibx string) {
	t.Helper()
	if out, err := s.Command(ibx, "machine", "pause", s.Name).CombinedOutput(); err != nil {
		t.Fatalf("ibx machine pause %s: %v\n%s", s.Name, err, out)
	}
}

func (s *Sender) Know(t testing.TB, m *Machine) {
	t.Helper()
	f, err := os.OpenFile(s.config, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(m.sshConfig()); err != nil {
		t.Fatal(err)
	}
}

func (s *Sender) FilesContaining(t testing.TB, secret string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(s.Home, func(path string, entry os.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		content, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(content), secret) {
			found = append(found, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}
