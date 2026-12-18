package main_test

import (
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	gomod, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		t.Fatalf("go env GOMOD: %v", err)
	}
	return filepath.Dir(strings.TrimSpace(string(gomod)))
}

func TestReleaseBuildMakesStaticFilesWithTheVersionAndChecksums(t *testing.T) {
	t.Parallel()

	out := t.TempDir()
	build := exec.Command(filepath.Join(repoRoot(t), "scripts", "build-release"), "v1.2.3", out)
	if msg, err := build.CombinedOutput(); err != nil {
		t.Fatalf("scripts/build-release: %v\n%s", err, msg)
	}

	machines := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}
	for arch, machine := range machines {
		path := filepath.Join(out, "ibx-linux-"+arch)
		f, err := elf.Open(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if f.Machine != machine {
			t.Errorf("%s is built for %v, want %v", path, f.Machine, machine)
		}
		for _, p := range f.Progs {
			if p.Type == elf.PT_INTERP || p.Type == elf.PT_DYNAMIC {
				t.Errorf("%s is linked dynamically, want a static file", path)
			}
		}
		_ = f.Close()
	}

	if runtime.GOOS == "linux" {
		if _, ok := machines[runtime.GOARCH]; ok {
			got, err := exec.Command(filepath.Join(out, "ibx-linux-"+runtime.GOARCH), "version").Output()
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != "ibx 1.2.3\n" {
				t.Errorf("ibx version printed %q, want %q", got, "ibx 1.2.3\n")
			}
		}
	}

	sums, err := os.ReadFile(filepath.Join(out, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	for arch := range machines {
		if !strings.Contains(string(sums), "  ibx-linux-"+arch+"\n") {
			t.Errorf("SHA256SUMS has no line for ibx-linux-%s:\n%s", arch, sums)
		}
	}
	check := exec.Command("sha256sum", "--check", "--strict", "SHA256SUMS")
	check.Dir = out
	if msg, err := check.CombinedOutput(); err != nil {
		t.Errorf("sha256sum --check: %v\n%s", err, msg)
	}
}

func TestReleaseBuildNeedsAVersion(t *testing.T) {
	t.Parallel()

	for _, version := range []string{"", "dev", "vdev"} {
		build := exec.Command(filepath.Join(repoRoot(t), "scripts", "build-release"), version, t.TempDir())
		if err := build.Run(); err == nil {
			t.Errorf("scripts/build-release %q succeeded, want it to refuse a development version", version)
		}
	}
}
