package settings

import (
	"slices"
	"strings"
)

const shellControl = ";&|<>`$\n\\(){}"

func (s Settings) Repeatable(command string) bool {
	if strings.ContainsAny(command, shellControl) {
		return false
	}
	return s.ForCommand(command).Repeatable
}

func (s Settings) ForCommand(command string) Command {
	words := strings.Fields(command)
	best, found := 0, Command{}
	for key, c := range s.Commands {
		keyWords := strings.Fields(key)
		if len(keyWords) == 0 || len(keyWords) > len(words) || len(keyWords) <= best {
			continue
		}
		if slices.Equal(keyWords, words[:len(keyWords)]) {
			best, found = len(keyWords), c
		}
	}
	return found
}

func (c Command) NeedsPermission() bool {
	return len(c.Secrets) > 0 || len(c.Withheld) > 0
}
