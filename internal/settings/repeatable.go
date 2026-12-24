package settings

import (
	"path"
	"slices"
	"strings"

	"github.com/QuantumFF/ibx/internal/commandline"
)

const shellControl = ";&|<>`$\n\\(){}"

func (s Settings) Repeatable(command string) bool {
	if strings.ContainsAny(command, shellControl) {
		return false
	}
	return s.ForCommand(command).Repeatable
}

func (s Settings) ForCommand(command string) Command {
	_, c, _ := s.Match(strings.Fields(command))
	return c
}

func (s Settings) Match(args []string) (key string, c Command, found bool) {
	for _, form := range commandline.Forms(args) {
		if key, c, found = s.longest(form); found {
			return key, c, true
		}
	}
	return "", Command{}, false
}

func (s Settings) longest(args []string) (string, Command, bool) {
	best, bestWords, found := "", 0, Command{}
	for key, c := range s.Commands {
		words := strings.Fields(key)
		if len(words) == 0 || len(words) > len(args) || !startsWith(args, words) {
			continue
		}
		if len(words) > bestWords || len(words) == bestWords && (len(key) > len(best) || len(key) == len(best) && key < best) {
			best, bestWords, found = key, len(words), c
		}
	}
	return best, found, bestWords > 0
}

func startsWith(args, words []string) bool {
	first := args[0]
	if !strings.Contains(words[0], "/") {
		first = path.Base(first)
	}
	return first == words[0] && slices.Equal(words[1:], args[1:len(words)])
}

func (c Command) NeedsPermission() bool {
	return len(c.Secrets) > 0 || len(c.Withheld) > 0
}
