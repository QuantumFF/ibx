package helper

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
)

const (
	lowNice          = 19
	ioprioWhoProcess = 1
	ioprioWhoPgrp    = 2
	ioprioClassIdle  = 3
	ioprioClassShift = 13
	ioprioIdle       = ioprioClassIdle << ioprioClassShift
)

func lowerThisThread() error {
	runtime.LockOSThread()
	if err := syscall.Setpriority(syscall.PRIO_PROCESS, 0, lowNice); err != nil {
		return err
	}
	return setIOPriority(ioprioWhoProcess, 0)
}

func lowerTree(pgid int) {
	_ = syscall.Setpriority(syscall.PRIO_PGRP, pgid, lowNice)
	_ = setIOPriority(ioprioWhoPgrp, pgid)
	for _, pid := range descendants(os.Getpid()) {
		threads, _ := filepath.Glob(filepath.Join("/proc", strconv.Itoa(pid), "task", "[0-9]*"))
		for _, thread := range threads {
			tid, err := strconv.Atoi(filepath.Base(thread))
			if err != nil {
				continue
			}
			_ = syscall.Setpriority(syscall.PRIO_PROCESS, tid, lowNice)
			_ = setIOPriority(ioprioWhoProcess, tid)
		}
	}
}

func setIOPriority(who, id int) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOPRIO_SET, uintptr(who), uintptr(id), ioprioIdle); errno != 0 {
		return errno
	}
	return nil
}
