package harness

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const testReadingsTag = "ibxtestreadings"

type build struct {
	once sync.Once
	bin  string
	err  error
}

var (
	buildDir string
	builds   sync.Map
)

func Main(m *testing.M) {
	dir, err := os.MkdirTemp("", "ibx-test-builds-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	buildDir = dir
	code := m.Run()
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}

func BuildIBX(t testing.TB, version string) string {
	t.Helper()
	return built(t, version)
}

func BuildOtherIBX(t testing.TB) string {
	t.Helper()
	return built(t, "", "-trimpath")
}

func BuildTestIBX(t testing.TB) string {
	t.Helper()
	return built(t, "", "-tags", testReadingsTag)
}

func built(t testing.TB, version string, flags ...string) string {
	t.Helper()
	if buildDir == "" {
		t.Fatal("building ibx needs harness.Main: add func TestMain(m *testing.M) { harness.Main(m) } to the package's tests")
	}
	key := strings.Join(append([]string{version}, flags...), "\x00")
	entry, _ := builds.LoadOrStore(key, &build{})
	b := entry.(*build)
	b.once.Do(func() { b.bin, b.err = goBuild(key, version, flags) })
	if b.err != nil {
		t.Fatal(b.err)
	}
	return b.bin
}

func goBuild(key, version string, flags []string) (string, error) {
	gomod, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		return "", fmt.Errorf("go env GOMOD: %w", err)
	}
	sum := sha256.Sum256([]byte(key))
	bin := filepath.Join(buildDir, hex.EncodeToString(sum[:6]), "ibx")
	args := append([]string{"build", "-o", bin}, flags...)
	if version != "" {
		args = append(args, "-ldflags", "-X main.version="+version)
	}
	cmd := exec.Command("go", append(args, "./cmd/ibx")...)
	cmd.Dir = filepath.Dir(strings.TrimSpace(string(gomod)))
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", errors.Join(fmt.Errorf("go build: %w", err), errors.New(string(out)))
	}
	return bin, nil
}
