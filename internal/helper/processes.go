package helper

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const prSetChildSubreaper = 36

func becomeSubreaper() error {
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetChildSubreaper, 1, 0); errno != 0 {
		return errno
	}
	return nil
}

func descendants(root int) []int {
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	children := map[int][]int{}
	for _, stat := range stats {
		pid, ppid, ok := parentOf(stat)
		if ok {
			children[ppid] = append(children[ppid], pid)
		}
	}
	var found []int
	queue := []int{root}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		for _, child := range children[next] {
			found = append(found, child)
			queue = append(queue, child)
		}
	}
	return found
}

func parentOf(statPath string) (pid, ppid int, ok bool) {
	data, err := os.ReadFile(statPath)
	if err != nil {
		return 0, 0, false
	}
	stat := string(data)
	end := strings.LastIndexByte(stat, ')')
	if end < 0 {
		return 0, 0, false
	}
	fields := strings.Fields(stat[end+1:])
	if len(fields) < 2 || fields[0] == "Z" {
		return 0, 0, false
	}
	pid, err = strconv.Atoi(strings.TrimSpace(stat[:strings.IndexByte(stat, ' ')]))
	if err != nil {
		return 0, 0, false
	}
	ppid, err = strconv.Atoi(fields[1])
	return pid, ppid, err == nil
}

func signalTree(pgid int, signal syscall.Signal) int {
	_ = syscall.Kill(-pgid, signal)
	left := descendants(os.Getpid())
	for _, pid := range left {
		_ = syscall.Kill(pid, signal)
	}
	return len(left)
}

func treeMemory(root int) uint64 {
	var total uint64
	for _, pid := range descendants(root) {
		total += processMemory(filepath.Join("/proc", strconv.Itoa(pid)))
	}
	return total
}

func processMemory(proc string) uint64 {
	if memory, ok := proportionalMemory(proc); ok {
		return memory
	}
	return residentMemory(proc)
}

func proportionalMemory(proc string) (uint64, bool) {
	data, err := os.ReadFile(filepath.Join(proc, "smaps_rollup"))
	if err != nil {
		return 0, false
	}
	for line := range strings.Lines(string(data)) {
		if fields := strings.Fields(line); len(fields) == 3 && fields[0] == "Pss:" {
			kib, err := strconv.ParseUint(fields[1], 10, 64)
			return kib << 10, err == nil
		}
	}
	return 0, false
}

func residentMemory(proc string) uint64 {
	data, err := os.ReadFile(filepath.Join(proc, "statm"))
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) < 2 {
		return 0
	}
	pages, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return pages * uint64(os.Getpagesize())
}

func largestReapedChild() uint64 {
	var usage syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_CHILDREN, &usage) != nil {
		return 0
	}
	return uint64(usage.Maxrss) << 10
}
