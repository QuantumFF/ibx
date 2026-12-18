package mirrorpath_test

import (
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/mirrorpath"
)

var paths = mirrorpath.Map{
	Mirrors: []string{"/home/ibx/.local/state/ibx/mirrors", "/var/home/ibx/.local/state/ibx/mirrors"},
	Roots:   []string{"/home/me/src/app", "/home/me/src/app-main/.git"},
}

func TestCommandReachesTheMirror(t *testing.T) {
	m := "/home/ibx/.local/state/ibx/mirrors"
	for command, want := range map[string]string{
		"cat /home/me/src/app/a.txt":                    "cat " + m + "/home/me/src/app/a.txt",
		"cd '/home/me/src/app' && ls":                   "cd '" + m + "/home/me/src/app' && ls",
		"ls /home/me/src/app;ls \"/home/me/src/app/b\"": "ls " + m + "/home/me/src/app;ls \"" + m + "/home/me/src/app/b\"",
		"git --git-dir=/home/me/src/app-main/.git log":  "git --git-dir=" + m + "/home/me/src/app-main/.git log",
		"cat /home/me/src/app-other/a.txt":              "cat /home/me/src/app-other/a.txt",
		"cat /x/home/me/src/app/a.txt":                  "cat /x/home/me/src/app/a.txt",
		"cat /home/me/src/app.txt":                      "cat /home/me/src/app.txt",
		"echo hi":                                       "echo hi",
	} {
		if got := paths.Command(command); got != want {
			t.Errorf("Command(%q) = %q, want %q", command, got, want)
		}
	}
}

func TestPathReachesTheMirror(t *testing.T) {
	if got, want := paths.Path("/home/me/src/app/pkg"), "/home/ibx/.local/state/ibx/mirrors/home/me/src/app/pkg"; got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
}

func TestOutputNamesTheSendersPaths(t *testing.T) {
	m := "/home/ibx/.local/state/ibx/mirrors"
	real := "/var/home/ibx/.local/state/ibx/mirrors"
	input := "at " + m + "/home/me/src/app/a.go:3\n" + real + "/home/me/src/app/b.go\n" + m + "-not/x\n/home/ibx/other\n" + m + "/home/me/src/app"
	want := "at /home/me/src/app/a.go:3\n/home/me/src/app/b.go\n" + m + "-not/x\n/home/ibx/other\n/home/me/src/app"
	for _, size := range []int{1, 2, 3, 7, 40, len(input)} {
		var out strings.Builder
		w := paths.Output(&out)
		for rest := input; rest != ""; {
			n := min(size, len(rest))
			if _, err := w.Write([]byte(rest[:n])); err != nil {
				t.Fatal(err)
			}
			rest = rest[n:]
		}
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Errorf("in writes of %d bytes the output is\n%q\nwant\n%q", size, out.String(), want)
		}
	}
}

func TestOutputHoldsBackOnlyWhatMayBeAMirrorPath(t *testing.T) {
	var out strings.Builder
	w := paths.Output(&out)
	if _, err := w.Write([]byte("progress 10%\nsaved to /home/ib")); err != nil {
		t.Fatal(err)
	}
	if want := "progress 10%\nsaved to "; out.String() != want {
		t.Errorf("before the rest arrives the output is %q, want %q", out.String(), want)
	}
}
