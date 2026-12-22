package main_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/harness"
)

type logEntry struct {
	Kind     string    `json:"kind"`
	Run      string    `json:"run"`
	Command  string    `json:"command"`
	Checkout string    `json:"checkout"`
	Dir      string    `json:"dir"`
	Sender   string    `json:"sender"`
	Agent    string    `json:"agent"`
	Session  string    `json:"session"`
	Machine  string    `json:"machine"`
	Reason   string    `json:"reason"`
	Rejoined bool      `json:"rejoined"`
	Lost     bool      `json:"lost"`
	Moved    bool      `json:"moved"`
	Repeats  string    `json:"repeats"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	ExitCode *int      `json:"exit_code"`
	Error    string    `json:"error"`
	Timing   *timing   `json:"timing"`
	Memory   uint64    `json:"peak_memory"`
}

type timing struct {
	Connect float64 `json:"connect_ms"`
	Push    float64 `json:"push_ms"`
	Command float64 `json:"command_ms"`
	Return  float64 `json:"return_ms"`
}

func readLog(t testing.TB, sender *harness.Sender, ibx string, args ...string) []logEntry {
	t.Helper()
	cmd := sender.Command(ibx, append([]string{"log", "--json"}, args...)...)
	exit, stdout, stderr := run(t, cmd)
	if exit != 0 {
		t.Fatalf("ibx log --json exited %d\n%s", exit, stderr)
	}
	var entries []logEntry
	for line := range strings.Lines(stdout) {
		var e logEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("ibx log --json printed a line that isn't JSON: %q: %v", line, err)
		}
		entries = append(entries, e)
	}
	return entries
}

func TestACommandRunHereIsLoggedAsKeptLocal(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)
	dir := t.TempDir()

	before := time.Now()
	cmd := sender.Command(ibx, "run", "exit 4")
	cmd.Dir = dir
	cmd.Env = append(cmd.Env, "IBX_AGENT=codex")
	if exit, _, stderr := run(t, cmd); exit != 4 {
		t.Fatalf("ibx run exited %d, want 4\n%s", exit, stderr)
	}

	entries := readLog(t, sender, ibx)
	if len(entries) != 1 {
		t.Fatalf("the log holds %d entries, want 1: %+v", len(entries), entries)
	}
	e := entries[0]
	if e.Kind != "local" || e.Command != "exit 4" || e.Dir != dir || e.Agent != "codex" || e.Machine != "" {
		t.Errorf("entry %+v, want a local entry for %q in %s from codex with no Machine", e, "exit 4", dir)
	}
	if !strings.Contains(e.Reason, "git") {
		t.Errorf("reason %q, want one that says the folder is outside git", e.Reason)
	}
	if e.ExitCode == nil || *e.ExitCode != 4 {
		t.Errorf("exit code %v, want 4", e.ExitCode)
	}
	if e.Sender == "" || e.Run == "" {
		t.Errorf("entry %+v names no Sender or Run", e)
	}
	if e.Start.Before(before.Add(-time.Second)) || e.End.Before(e.Start) || time.Since(e.End) > time.Minute {
		t.Errorf("start %s and end %s, want both during the test", e.Start, e.End)
	}
}

func TestAFailureOfIBXIsLogged(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)
	checkout := sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})
	sender.Pause(t, ibx)

	cmd := sender.Command(ibx, "run", "echo should not run")
	cmd.Dir = checkout
	if exit, _, stderr := run(t, cmd); exit != ibxFailure {
		t.Fatalf("ibx run with every Machine Paused exited %d, want %d\n%s", exit, ibxFailure, stderr)
	}

	entries := readLog(t, sender, ibx)
	if len(entries) != 1 {
		t.Fatalf("the log holds %d entries, want 1: %+v", len(entries), entries)
	}
	e := entries[0]
	if e.Kind != "run" || e.Checkout != checkout || e.ExitCode == nil || *e.ExitCode != ibxFailure || !strings.Contains(e.Error, "Paused") {
		t.Errorf("entry %+v, want a Run in %s that exited %d with an error that every Machine is Paused", e, checkout, ibxFailure)
	}
}

func TestTheLogFiltersByCheckoutAndTime(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)
	first := sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})
	second := sender.NewCheckout(t, map[string]string{"b.txt": "b\n"})

	send := func(dir, command string) {
		t.Helper()
		cmd := sender.Command(ibx, "run", command)
		cmd.Dir = dir
		run(t, cmd)
	}
	send(first, "first early")
	send(second, "second early")
	time.Sleep(20 * time.Millisecond)
	between := time.Now().Format(time.RFC3339Nano)
	time.Sleep(20 * time.Millisecond)
	send(first, "first late")

	commands := func(args ...string) string {
		t.Helper()
		var names []string
		for _, e := range readLog(t, sender, ibx, args...) {
			names = append(names, e.Command)
		}
		return strings.Join(names, ", ")
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "first early, second early, first late"},
		{[]string{"--checkout", first}, "first early, first late"},
		{[]string{"--checkout", second + "/."}, "second early"},
		{[]string{"--since", between}, "first late"},
		{[]string{"--until", between}, "first early, second early"},
		{[]string{"--since", "1h", "--checkout", first}, "first early, first late"},
		{[]string{"-n", "2"}, "second early, first late"},
	} {
		if got := commands(c.args...); got != c.want {
			t.Errorf("ibx log --json %s lists %q, want %q", strings.Join(c.args, " "), got, c.want)
		}
	}
}

func TestTheLogReadsAsATableForAPerson(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)

	cmd := sender.Command(ibx, "run", "exit 7")
	cmd.Dir = t.TempDir()
	run(t, cmd)

	exit, stdout, stderr := run(t, sender.Command(ibx, "log"))
	if exit != 0 {
		t.Fatalf("ibx log exited %d\n%s", exit, stderr)
	}
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "START") {
		t.Fatalf("ibx log printed %q, want a heading, one entry and its reason", stdout)
	}
	if fields := strings.Fields(lines[1]); len(fields) < 7 || fields[3] != "7" || fields[4] != "here" || strings.Join(fields[6:], " ") != "exit 7" {
		t.Errorf("entry line %q, want the start, time taken, exit 7, here, no agent and the command", lines[1])
	}
	if !strings.Contains(lines[2], "why: not inside a git repository") {
		t.Errorf("second line %q, want the reason it ran here", lines[2])
	}
}

func TestTheLogRefusesAnUnknownTime(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	sender := harness.NewSender(t)
	if exit, _, stderr := run(t, sender.Command(ibx, "log", "--since", "yesterday")); exit != ibxFailure || !hasIBXPrefix(stderr) {
		t.Errorf("ibx log --since yesterday exited %d with %q, want %d and an ibx message", exit, stderr, ibxFailure)
	}
}

func TestRunsOnAMachineAreLogged(t *testing.T) {
	t.Parallel()

	ibx := harness.BuildIBX(t, "")
	m := harness.StartMachines(t, 1)[0]
	sender := harness.NewSender(t, m)
	sender.AddMachine(t, ibx, m)
	checkout := sender.NewCheckout(t, map[string]string{"a.txt": "a\n"})

	for _, command := range []string{"cat a.txt", "sleep 1; exit 3"} {
		cmd := sender.Command(ibx, "run", command)
		cmd.Dir = checkout
		cmd.Env = append(cmd.Env, "IBX_AGENT=claude-code")
		run(t, cmd)
	}

	entries := readLog(t, sender, ibx, "--checkout", checkout)
	if len(entries) != 2 {
		t.Fatalf("the log holds %d entries for the Checkout, want 2: %+v", len(entries), entries)
	}
	for i, want := range []int{0, 3} {
		e := entries[i]
		if e.Kind != "run" || e.Machine != m.Name || e.Reason == "" || e.Agent != "claude-code" || e.Error != "" {
			t.Errorf("entry %+v, want a Run on %s by claude-code with a reason and no error", e, m.Name)
		}
		if e.ExitCode == nil || *e.ExitCode != want {
			t.Errorf("entry for %q has exit code %v, want %d", e.Command, e.ExitCode, want)
		}
	}
	if took := entries[1].End.Sub(entries[1].Start); took < time.Second {
		t.Errorf("the Run that slept 1s took %s in the log", took)
	}
	took := entries[1].End.Sub(entries[1].Start)
	if s := entries[1].Timing; s == nil || s.Connect <= 0 || s.Push <= 0 || s.Command < 1000 || s.Return <= 0 ||
		s.Connect+s.Push+s.Command+s.Return > float64(took.Milliseconds()+1) {
		t.Errorf("the Run that slept 1s took %s and logged the steps %+v, want each step timed and the command at least 1000 ms", took, s)
	}
	if entries[0].Run == entries[1].Run {
		t.Errorf("both Runs share the id %q", entries[0].Run)
	}
}

func TestTheLogIsSearchedByCommandMachineAndExitCode(t *testing.T) {
	t.Parallel()
	s := newSenderOnly(t)
	for _, command := range []string{"echo needle", "exit 3", "true"} {
		s.ibxRun(t, s.checkout, command)
	}
	elsewhere := t.TempDir()
	s.ibxRun(t, elsewhere, "echo needle here")

	commands := func(args ...string) string {
		t.Helper()
		var names []string
		for _, e := range readLog(t, s.sender, s.ibx, args...) {
			names = append(names, e.Command)
		}
		return strings.Join(names, ", ")
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--command", "needle"}, "echo needle, echo needle here"},
		{[]string{"--machine", s.sender.Name}, "echo needle, exit 3, true"},
		{[]string{"--machine", "nowhere"}, ""},
		{[]string{"--exit", "3"}, "exit 3"},
		{[]string{"--exit", "failed"}, "exit 3"},
		{[]string{"--exit", "0", "--command", "needle", "--checkout", s.checkout}, "echo needle"},
	} {
		if got := commands(c.args...); got != c.want {
			t.Errorf("ibx log --json %s lists %q, want %q", strings.Join(c.args, " "), got, c.want)
		}
	}
	if exit, _, stderr := run(t, s.sender.Command(s.ibx, "log", "--exit", "some")); exit != ibxFailure || !strings.Contains(stderr, "not an exit code") {
		t.Errorf("ibx log --exit some exited %d with %q, want %d and a message about the exit code", exit, stderr, ibxFailure)
	}
}
