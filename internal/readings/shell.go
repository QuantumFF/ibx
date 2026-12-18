package readings

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const shellSection = "--ibx-readings--"

func ShellScript(stateDir, diskPath string) string {
	script := "cat /proc/meminfo; echo " + shellSection +
		"; p=" + quote(diskPath) + "; while [ ! -e \"$p\" ]; do p=$(dirname \"$p\"); done; df -Pk \"$p\""
	if overridable {
		script += "; echo " + shellSection + "; cat " + quote(stateDir+"/"+OverrideFile) + " 2>/dev/null || true"
	}
	return script
}

func ParseShell(output string) (Disk, Memory, error) {
	sections := strings.Split(output, shellSection+"\n")
	if len(sections) < 2 {
		return Disk{}, Memory{}, errors.New("the Machine sent no readings")
	}
	memory, err := parseMeminfo([]byte(sections[0]))
	if err != nil {
		return Disk{}, Memory{}, err
	}
	disk, err := parseDF(sections[1])
	if err != nil {
		return Disk{}, Memory{}, err
	}
	if len(sections) > 2 && strings.TrimSpace(sections[2]) != "" {
		var v values
		if err := json.Unmarshal([]byte(sections[2]), &v); err != nil {
			return Disk{}, Memory{}, fmt.Errorf("the Machine's %s is not valid: %w", OverrideFile, err)
		}
		if v.Disk != nil {
			disk = *v.Disk
		}
		if v.Memory != nil {
			memory = *v.Memory
		}
	}
	return disk, memory, nil
}

func parseDF(output string) (Disk, error) {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	fields := strings.Fields(lines[len(lines)-1])
	for i := 0; i+3 < len(fields); i++ {
		total, errTotal := strconv.ParseUint(fields[i], 10, 64)
		_, errUsed := strconv.ParseUint(fields[i+1], 10, 64)
		free, errFree := strconv.ParseUint(fields[i+2], 10, 64)
		if errTotal == nil && errUsed == nil && errFree == nil && strings.HasSuffix(fields[i+3], "%") {
			return Disk{Total: total * 1024, Free: free * 1024}, nil
		}
	}
	return Disk{}, fmt.Errorf("df printed %q, which ibx can't read", output)
}

func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
