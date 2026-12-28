package helper

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

const (
	heldMemory      = 128 << 20
	prSetDumpable   = 4
	holdersOfMemory = 3
)

func hold(path string, hidden bool) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	if _, err := syscall.Mmap(int(file.Fd()), 0, heldMemory, syscall.PROT_READ, syscall.MAP_SHARED|syscall.MAP_POPULATE); err != nil {
		return err
	}
	if hidden {
		if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0); errno != 0 {
			return errno
		}
	}
	fmt.Println("held")
	_, err = io.Copy(io.Discard, os.Stdin)
	return err
}

func memoryOfHolders(t *testing.T, holders int, mode string) uint64 {
	t.Helper()
	path := filepath.Join(t.TempDir(), "memory")
	if err := os.WriteFile(path, make([]byte, heldMemory), 0o600); err != nil {
		t.Fatal(err)
	}
	before := treeMemory(os.Getpid())
	for range holders {
		cmd := exec.Command(os.Args[0], "hold", path, mode)
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = stdin.Close()
			_ = cmd.Wait()
		})
		if line, _ := bufio.NewReader(stdout).ReadString('\n'); line != "held\n" {
			t.Fatalf("the process holding the memory said %q", line)
		}
	}
	return treeMemory(os.Getpid()) - before
}

func TestMemoryThatProcessesShareCountsOnce(t *testing.T) {
	if got := memoryOfHolders(t, holdersOfMemory, "open"); got < heldMemory || got >= 2*heldMemory {
		t.Errorf("%d processes sharing %d MiB count as %d MiB", holdersOfMemory, heldMemory>>20, got>>20)
	}
}

func TestAProcessThatHidesItsSharesCountsItsResidentMemory(t *testing.T) {
	if got := memoryOfHolders(t, 1, "hidden"); got < heldMemory {
		t.Errorf("a process holding %d MiB counts as %d MiB", heldMemory>>20, got>>20)
	}
}
