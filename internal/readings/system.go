package readings

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const userHZ = 100

type System struct {
	Proc string
	Sys  string
}

func NewSystem() System {
	return System{Proc: "/proc", Sys: "/sys"}
}

func (System) Now() time.Time {
	return time.Now()
}

func (System) Disk(path string) (Disk, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return Disk{}, fmt.Errorf("reading the free space at %s: %w", path, err)
	}
	size := uint64(st.Bsize)
	return Disk{Total: st.Blocks * size, Free: st.Bavail * size}, nil
}

func (s System) Memory() (Memory, error) {
	data, err := os.ReadFile(filepath.Join(s.Proc, "meminfo"))
	if err != nil {
		return Memory{}, err
	}
	return parseMeminfo(data)
}

func parseMeminfo(data []byte) (Memory, error) {
	var m Memory
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		kib, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			m.Total = kib * 1024
		case "MemAvailable:":
			m.Available = kib * 1024
		}
	}
	if m.Total == 0 {
		return Memory{}, errors.New("meminfo has no MemTotal line")
	}
	return m, nil
}

func (s System) CPU() (CPU, error) {
	data, err := os.ReadFile(filepath.Join(s.Proc, "stat"))
	if err != nil {
		return CPU{}, err
	}
	var c CPU
	found := false
	for line := range strings.Lines(string(data)) {
		fields := strings.Fields(line)
		switch {
		case len(fields) > 0 && fields[0] == "cpu":
			found = true
			var total, idle uint64
			for i, field := range fields[1:] {
				ticks, err := strconv.ParseUint(field, 10, 64)
				if err != nil {
					return CPU{}, fmt.Errorf("reading CPU times: %w", err)
				}
				if i >= 8 {
					break
				}
				total += ticks
				if i == 3 || i == 4 {
					idle += ticks
				}
			}
			c.Total = ticksToDuration(total)
			c.Busy = ticksToDuration(total - idle)
		case len(fields) > 0 && strings.HasPrefix(fields[0], "cpu"):
			c.Cores++
		}
	}
	if !found {
		return CPU{}, errors.New("stat has no cpu line")
	}
	return c, nil
}

func (s System) Load() (Load, error) {
	data, err := os.ReadFile(filepath.Join(s.Proc, "loadavg"))
	if err != nil {
		return Load{}, err
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return Load{}, errors.New("loadavg is empty")
	}
	average, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return Load{}, fmt.Errorf("reading the load average: %w", err)
	}
	return Load{Average: average}, nil
}

func ticksToDuration(ticks uint64) time.Duration {
	return time.Duration(ticks) * time.Second / userHZ
}

func (s System) Power() (Power, error) {
	dir := filepath.Join(s.Sys, "class", "power_supply")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return Power{Plugged: true}, nil
	}
	if err != nil {
		return Power{}, err
	}
	var p Power
	mains, online := false, false
	discharging := false
	for _, e := range entries {
		read := func(name string) string {
			data, _ := os.ReadFile(filepath.Join(dir, e.Name(), name))
			return strings.TrimSpace(string(data))
		}
		switch read("type") {
		case "Mains":
			mains = true
			online = online || read("online") == "1"
		case "Battery":
			p.Battery = true
			discharging = discharging || read("status") == "Discharging"
		}
	}
	switch {
	case !p.Battery:
		p.Plugged = true
	case mains:
		p.Plugged = online
	default:
		p.Plugged = !discharging
	}
	return p, nil
}

func (s System) Programs() ([]Program, error) {
	entries, err := os.ReadDir(s.Proc)
	if err != nil {
		return nil, err
	}
	boot := s.boot()
	var programs []Program
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.Proc, e.Name(), "stat"))
		if err != nil {
			continue
		}
		if p, ok := parseStat(string(data), boot); ok {
			programs = append(programs, p)
		}
	}
	return programs, nil
}

func parseStat(stat string, boot time.Time) (Program, bool) {
	open, end := strings.IndexByte(stat, '('), strings.LastIndexByte(stat, ')')
	if open < 0 || end < open {
		return Program{}, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(stat[:open]))
	if err != nil {
		return Program{}, false
	}
	fields := strings.Fields(stat[end+1:])
	if len(fields) < 22 {
		return Program{}, false
	}
	ppid, err := strconv.Atoi(fields[1])
	if err != nil {
		return Program{}, false
	}
	var ticks, reaped uint64
	for i, field := range fields[11:15] {
		n, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return Program{}, false
		}
		ticks += n
		if i >= 2 {
			reaped += n
		}
	}
	p := Program{PID: pid, PPID: ppid, Name: stat[open+1 : end], CPU: ticksToDuration(ticks), Reaped: ticksToDuration(reaped)}
	if sinceBoot, err := strconv.ParseUint(fields[19], 10, 64); err == nil && !boot.IsZero() {
		p.Started = boot.Add(ticksToDuration(sinceBoot))
	}
	if pages, err := strconv.ParseUint(fields[21], 10, 64); err == nil {
		p.Memory = pages * uint64(os.Getpagesize())
	}
	return p, true
}

func (s System) boot() time.Time {
	data, err := os.ReadFile(filepath.Join(s.Proc, "stat"))
	if err != nil {
		return time.Time{}
	}
	for line := range strings.Lines(string(data)) {
		if text, found := strings.CutPrefix(line, "btime "); found {
			if seconds, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err == nil {
				return time.Unix(seconds, 0)
			}
		}
	}
	return time.Time{}
}

func (s System) Detail(pid int, variables ...string) Detail {
	dir := filepath.Join(s.Proc, strconv.Itoa(pid))
	var d Detail
	if data, err := os.ReadFile(filepath.Join(dir, "cmdline")); err == nil && len(data) > 0 {
		d.Args = strings.Split(strings.TrimRight(string(data), "\x00"), "\x00")
	}
	d.Dir, _ = os.Readlink(filepath.Join(dir, "cwd"))
	data, err := os.ReadFile(filepath.Join(dir, "environ"))
	if err != nil {
		return d
	}
	d.Env = map[string]string{}
	for pair := range strings.SplitSeq(string(data), "\x00") {
		if name, value, found := strings.Cut(pair, "="); found && slices.Contains(variables, name) {
			d.Env[name] = value
		}
	}
	return d
}
