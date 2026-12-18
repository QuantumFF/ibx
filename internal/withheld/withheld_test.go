package withheld_test

import (
	"testing"

	"github.com/QuantumFF/ibx/internal/withheld"
)

func TestWhichFilesAreWithheld(t *testing.T) {
	project := withheld.Rules{Patterns: []string{"keys", "config/*.pem", "/root.secret", ".env.example.local"}}
	cases := []struct {
		file string
		want bool
	}{
		{".env", true},
		{"apps/web/.env", true},
		{".env.local", true},
		{"apps/web/.env.production", true},
		{".env.example", false},
		{"apps/web/.env.sample", false},
		{".env.template", false},
		{".env.example.local", true},
		{"sub.env.txt", false},
		{"env", false},
		{".envrc", false},
		{".env/inside", true},
		{"keys/deploy.key", true},
		{"apps/keys/a/b", true},
		{"keys.txt", false},
		{"config/tls.pem", true},
		{"apps/config/tls.pem", false},
		{"config/tls.key", false},
		{"root.secret", true},
		{"sub/root.secret", false},
		{"code.go", false},
	}
	for _, c := range cases {
		if got := project.Withholds(c.file); got != c.want {
			t.Errorf("Withholds(%q) = %v, want %v", c.file, got, c.want)
		}
	}
}
