package settings

import (
	"maps"
	"slices"
	"strings"
)

func (s Settings) HeavyPrograms() []string {
	programs := map[string]bool{}
	for command, c := range s.Commands {
		if !c.Heavy {
			continue
		}
		if program := firstProgram(command); program != "" {
			programs[program] = true
		}
	}
	return slices.Sorted(maps.Keys(programs))
}

func firstProgram(command string) string {
	for _, word := range strings.Fields(command) {
		switch {
		case strings.Contains(word, "="):
			continue
		case strings.Contains(word, "/") && !strings.HasPrefix(word, "/"):
			return ""
		}
		return word
	}
	return ""
}
