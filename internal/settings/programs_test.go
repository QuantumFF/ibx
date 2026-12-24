package settings

import (
	"slices"
	"testing"
)

func TestHeavyProgramsAreTheFirstWordsOfHeavyCommands(t *testing.T) {
	s := Settings{Commands: map[string]Command{
		"pnpm test":         {Heavy: true},
		"pnpm lint":         {Heavy: true},
		"cargo build":       {Heavy: true},
		"git status":        {Short: true},
		"CI=1 make check":   {Heavy: true},
		"./gradlew build":   {Heavy: true},
		"/opt/tool/bin/run": {Heavy: true},
	}}
	got := s.HeavyPrograms()
	want := []string{"/opt/tool/bin/run", "cargo", "make", "pnpm"}
	if !slices.Equal(got, want) {
		t.Errorf("HeavyPrograms() = %q, want %q", got, want)
	}
}
