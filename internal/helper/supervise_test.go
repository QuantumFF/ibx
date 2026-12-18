package helper

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 4 && os.Args[1] == "helper" && os.Args[2] == "supervise" {
		go func() {
			for {
				runtime.GC()
				time.Sleep(time.Millisecond)
			}
		}()
		if err := Main(os.Args[2:], os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestARunStaysSupervisedThroughGarbageCollection(t *testing.T) {
	state := t.TempDir()
	checkout := t.TempDir()
	req := Request{
		Op:       OpStart,
		State:    state,
		Run:      "abc123",
		Dir:      checkout,
		Command:  "sleep 3",
		Mirrors:  filepath.Join(state, "mirrors"),
		Mirror:   "m",
		Checkout: checkout,
		GitDir:   ".git",
		Mirrored: []string{checkout},
	}
	d, err := findRun(state, req.Run, req.Part)
	if err != nil {
		t.Fatal(err)
	}
	if err := start(d, req); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if data, err := os.ReadFile(d.pid()); err == nil {
			if pid, err := strconv.Atoi(string(data)); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if !d.finished() && !d.supervised() {
			t.Fatal("the Run reads as unsupervised while its supervisor is still running it")
		}
	}
}
