package helper

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

const (
	partialMark     = ".partial-"
	unusedHelperFor = time.Hour
	startedByFile   = "helper"
)

var helperFile = regexp.MustCompile(`^ibx-[0-9a-f]{16}(\.partial-[0-9a-f]+)?$`)

func (d runDir) startedBy() string { return d.file(startedByFile) }

func (d runDir) recordHelper() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	return os.WriteFile(d.startedBy(), []byte(self), 0o600)
}

func (d runDir) otherHelper() string {
	data, err := os.ReadFile(d.startedBy())
	if err != nil {
		return ""
	}
	started := string(data)
	self, err := os.Executable()
	if err != nil || started == self {
		return ""
	}
	if info, err := os.Stat(started); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return started
}

func handOver(other string, request []byte, input *bufio.Reader, out io.Writer) error {
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	go func() {
		defer func() { _ = w.Close() }()
		if _, err := w.Write(request); err != nil {
			return
		}
		_, _ = io.Copy(w, input)
	}()
	cmd := exec.Command(other, "helper")
	cmd.Stdin = r
	cmd.Stdout = out
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func deleteUnusedHelpers(helpers, state string) {
	if helpers == "" {
		return
	}
	if !filepath.IsAbs(helpers) {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		helpers = filepath.Join(home, helpers)
	}
	entries, err := os.ReadDir(helpers)
	if err != nil {
		return
	}
	used := helpersInUse(state)
	if self, err := os.Executable(); err == nil {
		used[filepath.Base(self)] = true
	}
	for _, e := range entries {
		if !helperFile.MatchString(e.Name()) || used[e.Name()] {
			continue
		}
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) < unusedHelperFor {
			continue
		}
		_ = os.Remove(filepath.Join(helpers, e.Name()))
	}
}

func helpersInUse(state string) map[string]bool {
	used := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join(runsDir(state), "*", "*", startedByFile))
	for _, f := range files {
		if data, err := os.ReadFile(f); err == nil {
			used[filepath.Base(string(data))] = true
		}
	}
	return used
}
