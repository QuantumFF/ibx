package runlog_test

import (
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/runlog"
)

func code(n int) *int { return &n }

func logged(t *testing.T) string {
	t.Helper()
	state := t.TempDir()
	start := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	for i, e := range []runlog.Entry{
		{Kind: runlog.KindRun, Command: "go test ./...", Machine: "desk", Checkout: "/src/a", ExitCode: code(0)},
		{Kind: runlog.KindRun, Command: "go test ./internal/...", Machine: "tower", Checkout: "/src/a", ExitCode: code(1)},
		{Kind: runlog.KindRun, Command: "make lint", Machine: "desk", Checkout: "/src/b", ExitCode: code(2)},
		{Kind: runlog.KindLocal, Command: "go vet", Checkout: "/src/b", ExitCode: code(0)},
		{Kind: runlog.KindRun, Command: "go build", Machine: "tower", Checkout: "/src/b", Error: "lost the Machine"},
	} {
		e.Start = start.Add(time.Duration(i) * time.Hour)
		e.End = e.Start.Add(time.Minute)
		if err := runlog.Append(state, e); err != nil {
			t.Fatal(err)
		}
	}
	return state
}

func commands(t *testing.T, state string, f runlog.Filter) string {
	t.Helper()
	entries, err := runlog.Read(state, f)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Command)
	}
	return strings.Join(names, ", ")
}

func TestTheLogIsSearchedByCommandMachineCheckoutExitAndTime(t *testing.T) {
	state := logged(t)
	for name, c := range map[string]struct {
		filter runlog.Filter
		want   string
	}{
		"part of a command": {runlog.Filter{Search: "go test"}, "go test ./..., go test ./internal/..."},
		"a Machine":         {runlog.Filter{Machine: "tower"}, "go test ./internal/..., go build"},
		"a Checkout":        {runlog.Filter{Checkout: "/src/b"}, "make lint, go vet, go build"},
		"an exit code":      {runlog.Filter{ExitCode: code(0)}, "go test ./..., go vet"},
		"failures":          {runlog.Filter{Failed: true}, "go test ./internal/..., make lint, go build"},
		"a time": {runlog.Filter{
			Since: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC),
			Until: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC),
		}, "go test ./internal/..., make lint"},
		"several at once": {runlog.Filter{Search: "go", Checkout: "/src/b", Failed: true}, "go build"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := commands(t, state, c.filter); got != c.want {
				t.Errorf("found %q, want %q", got, c.want)
			}
		})
	}
}

func TestSearchWordsAreParsed(t *testing.T) {
	now := time.Date(2026, 12, 18, 14, 0, 0, 0, time.Local)
	for text, want := range map[string]time.Time{
		"2h":               now.Add(-2 * time.Hour),
		"2026-12-17":       time.Date(2026, 12, 17, 0, 0, 0, 0, time.Local),
		"2026-12-17T08:30": time.Date(2026, 12, 17, 8, 30, 0, 0, time.Local),
		"":                 {},
	} {
		if got, err := runlog.ParseWhen(text, now); err != nil || !got.Equal(want) {
			t.Errorf("ParseWhen(%q) = %v, %v; want %v", text, got, err, want)
		}
	}
	if _, err := runlog.ParseWhen("yesterday", now); err == nil {
		t.Error("ParseWhen accepted yesterday")
	}
	var f runlog.Filter
	if err := f.SetExit("failed"); err != nil || !f.Failed || f.ExitCode != nil {
		t.Errorf("SetExit(failed) gave %+v, %v", f, err)
	}
	f = runlog.Filter{}
	if err := f.SetExit("3"); err != nil || f.Failed || f.ExitCode == nil || *f.ExitCode != 3 {
		t.Errorf("SetExit(3) gave %+v, %v", f, err)
	}
	if err := f.SetExit("bad"); err == nil {
		t.Error("SetExit accepted bad")
	}
}
