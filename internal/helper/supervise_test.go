package helper

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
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

func startSleeper(t *testing.T, state string) int {
	t.Helper()
	checkout := t.TempDir()
	pidFile := filepath.Join(checkout, "pid")
	req := Request{Op: OpStart, State: state, Run: "abc124", Dir: checkout, Command: "echo $$ > pid; exec sleep 5", InPlace: true}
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
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		data, err := os.ReadFile(pidFile)
		if pid, err2 := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && err2 == nil {
			return pid
		}
	}
	t.Fatal("the Run never wrote its process ID")
	return 0
}

func priorities(t *testing.T, pid int) (nice int, ioClass int) {
	t.Helper()
	prio, err := syscall.Getpriority(syscall.PRIO_PROCESS, pid)
	if err != nil {
		t.Fatal(err)
	}
	ioprio, _, errno := syscall.Syscall(syscall.SYS_IOPRIO_GET, ioprioWhoProcess, uintptr(pid), 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	return 20 - prio, int(ioprio) >> ioprioClassShift
}

func TestALowPriorityRunGetsLowCPUAndIOPriority(t *testing.T) {
	state := t.TempDir()
	askSettings(t, state, SettingChange{Name: "low_priority", Value: "always"})
	nice, class := priorities(t, startSleeper(t, state))
	if nice != lowNice || class != ioprioClassIdle {
		t.Errorf("the Run has nice %d and I/O class %d, want %d and the idle class %d", nice, class, lowNice, ioprioClassIdle)
	}
}

func TestARunWithoutLowPriorityKeepsTheHelpersPriority(t *testing.T) {
	state := t.TempDir()
	ownNice, _ := priorities(t, os.Getpid())
	nice, class := priorities(t, startSleeper(t, state))
	if nice != ownNice || class == ioprioClassIdle {
		t.Errorf("the Run has nice %d and I/O class %d, want nice %d and not the idle class", nice, class, ownNice)
	}
}
