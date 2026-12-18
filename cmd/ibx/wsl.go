package main

import (
	"os"

	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/report"
	"github.com/QuantumFF/ibx/internal/wsl"
)

func noticeWSL() {
	osRelease, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	if !wsl.Detected(os.Getenv, string(osRelease)) {
		return
	}
	d, err := dirs.Resolve(version, os.Getenv)
	if err != nil || !wsl.FirstTime(d.State) {
		return
	}
	report.Say(wsl.Notice)
}
