package helper

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAMachineWithAnotherProcessorGetsAHelperOfTheRunningBuild(t *testing.T) {
	repo := t.TempDir()
	command := func(name string, args ...string) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
	}
	commit := func(program string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte(program), 0o644); err != nil {
			t.Fatal(err)
		}
		command("git", "add", "main.go", "go.mod")
		command("git", "-c", "user.name=ibx test", "-c", "user.email=test@ibx.invalid", "commit", "--quiet", "--message", "change")
	}
	beside := t.TempDir()
	build := func(name string, env ...string) program {
		t.Helper()
		out := filepath.Join(beside, name)
		command("env", append(env, "go", "build", "-buildvcs=true", "-trimpath", "-ldflags", "-s -w", "-o", out)...)
		built, err := inspect(out)
		if err != nil {
			t.Fatal(err)
		}
		return built
	}
	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.test\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	command("git", "init", "--quiet")
	commit("package main\n\nfunc main() {}\n")
	running, helper := build("ibx", "GOARCH=amd64"), build("ibx-linux-arm64", "GOARCH=arm64")
	self := filepath.Join(beside, "ibx")
	if got, err := besideFor(running, self, "arm64"); err != nil || got != helper {
		t.Fatalf("ibx chose %+v: %v, want the helper of its own commit, %+v", got, err, helper)
	}

	if err := os.Rename(helper.path, helper.path+".previous"); err != nil {
		t.Fatal(err)
	}
	commit("package main\n\nfunc main() { println() }\n")
	build("ibx-linux-arm64", "GOARCH=arm64")
	if got, err := besideFor(running, self, "arm64"); err != nil || got.path != helper.path+".previous" || got.name != helper.name {
		t.Errorf("after an update, ibx chose %+v: %v, want the copy of its own commit", got, err)
	}
	if err := os.Remove(helper.path + ".previous"); err != nil {
		t.Fatal(err)
	}
	if got, err := besideFor(running, self, "arm64"); err == nil {
		t.Errorf("without a helper of its own commit, ibx chose %+v", got)
	}

	plan := Plan{Binary: helper.path, Path: "helpers/" + helper.name}
	if err := plan.Install(); err == nil || !strings.Contains(err.Error(), "an update replaced") {
		t.Errorf("copying a file that changed after it was chosen gave %v", err)
	}
}
