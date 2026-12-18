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
	words := strings.Fields(command)
	best, repeatable := 0, false
	for key, c := range s.Commands {
		keyWords := strings.Fields(key)
		if len(keyWords) == 0 || len(keyWords) > len(words) || len(keyWords) <= best {
			continue
		}
		if slices.Equal(keyWords, words[:len(keyWords)]) {
			best, repeatable = len(keyWords), c.Repeatable
		}
	}
	return repeatable
}
