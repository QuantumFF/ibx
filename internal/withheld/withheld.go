package withheld

import (
	"path"
	"slices"
	"strings"
)

var (
	DefaultPatterns = []string{".env", ".env.*"}
	templates       = []string{".env.example", ".env.sample", ".env.template"}
)

type Rules struct {
	Patterns []string
}

func (r Rules) Withholds(file string) bool {
	file = strings.TrimPrefix(path.Clean(file), "/")
	if matchesAny(r.Patterns, file) {
		return true
	}
	return matchesAny(DefaultPatterns, file) && !slices.Contains(templates, path.Base(file))
}

func matchesAny(patterns []string, file string) bool {
	for _, p := range patterns {
		if matches(p, file) {
			return true
		}
	}
	return false
}

func matches(pattern, file string) bool {
	pattern = strings.TrimSuffix(pattern, "/")
	anchored := strings.Contains(pattern, "/")
	pattern = strings.TrimPrefix(pattern, "/")
	parts := strings.Split(file, "/")
	for i := range parts {
		subject := parts[i]
		if anchored {
			subject = strings.Join(parts[:i+1], "/")
		}
		if ok, _ := path.Match(pattern, subject); ok {
			return true
		}
	}
	return false
}

func (r Rules) Pathspecs() []string {
	var specs []string
	for _, p := range append(slices.Clone(DefaultPatterns), r.Patterns...) {
		p = strings.TrimSuffix(p, "/")
		if strings.Contains(p, "/") {
			p = strings.TrimPrefix(p, "/")
		} else {
			p = "**/" + p
		}
		specs = append(specs, ":(glob)"+p, ":(glob)"+p+"/**")
	}
	return specs
}
