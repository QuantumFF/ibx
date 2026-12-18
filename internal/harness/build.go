package harness

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const testReadingsTag = "ibxtestreadings"

func BuildIBX(t testing.TB, version string) string {
	t.Helper()
	return build(t, version)
}

func BuildOtherIBX(t testing.TB) string {
	t.Helper()
	return build(t, "", "-trimpath")
}

func BuildTestIBX(t testing.TB) string {
	t.Helper()
	return build(t, "", "-tags", testReadingsTag)
}

func build(t testing.TB, version string, flags ...string) string {
	t.Helper()
	gomod, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		t.Fatalf("go env GOMOD: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "ibx")
	args := append([]string{"build", "-o", bin}, flags...)
	if version != "" {
		args = append(args, "-ldflags", "-X main.version="+version)
	}
	cmd := exec.Command("go", append(args, "./cmd/ibx")...)
	cmd.Dir = filepath.Dir(strings.TrimSpace(string(gomod)))
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}
