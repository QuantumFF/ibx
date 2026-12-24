package launcher_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/launcher"
)

func unescapeString(t *testing.T, value string) string {
	t.Helper()
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] != '\\' {
			out.WriteByte(value[i])
			continue
		}
		i++
		if i == len(value) {
			t.Fatalf("%q ends with a lone backslash", value)
		}
		switch value[i] {
		case '\\':
			out.WriteByte('\\')
		case 's':
			out.WriteByte(' ')
		default:
			t.Fatalf("%q has the escape \\%c", value, value[i])
		}
	}
	return out.String()
}

func splitExec(t *testing.T, line string) []string {
	t.Helper()
	var args []string
	var arg strings.Builder
	started, quoted := false, false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '%':
			i++
			if i == len(line) || line[i] != '%' {
				t.Fatalf("Exec %q has a field code or a lone %%", line)
			}
			arg.WriteByte('%')
			started = true
		case quoted && c == '\\':
			i++
			if i == len(line) || !strings.ContainsRune("\"`$\\", rune(line[i])) {
				t.Fatalf("Exec %q escapes a character the spec doesn't allow inside quotes", line)
			}
			arg.WriteByte(line[i])
		case c == '"':
			quoted, started = !quoted, true
		case !quoted && c == ' ':
			if started {
				args = append(args, arg.String())
				arg.Reset()
				started = false
			}
		case !quoted && strings.ContainsRune("\t\n\"'\\><~|&;$*?#()`", rune(c)):
			t.Fatalf("Exec %q has the reserved character %q outside quotes", line, c)
		default:
			arg.WriteByte(c)
			started = true
		}
	}
	if quoted {
		t.Fatalf("Exec %q leaves a quote open", line)
	}
	if started {
		args = append(args, arg.String())
	}
	return args
}

func entryValues(t *testing.T, path string) map[string]string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for line := range strings.Lines(string(content)) {
		key, value, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		if ok {
			values[key] = value
		}
	}
	return values
}

func TestTheEntryStartsTheExecutableAtAnyPath(t *testing.T) {
	t.Parallel()
	for _, program := range []string{
		"/usr/bin/ibx",
		"/opt/my tools/ibx",
		`/home/a/$HOME/"quoted"/back\slash/ibx`,
		"/tmp/100%/ibx",
		"/tmp/it's (new) #1; `x` & ~y | *?<>/ibx",
	} {
		t.Run(program, func(t *testing.T) {
			t.Parallel()
			l := launcher.Launcher{Entry: filepath.Join(t.TempDir(), "applications", "ibx-dashboard.desktop"), Name: "ibx dashboard"}
			if err := l.Install(program, "dashboard", "--open"); err != nil {
				t.Fatal(err)
			}
			values := entryValues(t, l.Entry)
			if got := splitExec(t, unescapeString(t, values["Exec"])); !slices.Equal(got, []string{program, "dashboard", "--open"}) {
				t.Errorf("Exec=%s reads as %q", values["Exec"], got)
			}
			if icon := unescapeString(t, values["Icon"]); icon != l.Icon() {
				t.Errorf("Icon=%s reads as %q, want %q", values["Icon"], icon, l.Icon())
			}
			if validate, err := exec.LookPath("desktop-file-validate"); err == nil {
				if out, err := exec.Command(validate, l.Entry).CombinedOutput(); err != nil || len(out) > 0 {
					t.Errorf("desktop-file-validate: %v\n%s", err, out)
				}
			}
		})
	}
}

func TestTheEntryRefusesAPathWithAControlCharacter(t *testing.T) {
	t.Parallel()
	l := launcher.Launcher{Entry: filepath.Join(t.TempDir(), "ibx-dashboard.desktop"), Name: "ibx dashboard"}
	if err := l.Install("/tmp/a\nb/ibx", "dashboard"); err == nil {
		t.Error("Install accepted a path with a newline")
	}
	if _, err := os.Stat(l.Entry); !os.IsNotExist(err) {
		t.Errorf("Install wrote %s for a path it refused: %v", l.Entry, err)
	}
}
