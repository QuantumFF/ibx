package routing_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumFF/ibx/internal/routing"
)

func checkoutWithIgnoredScratch() routing.Place {
	return routing.Place{
		Dir:  "/src/shop",
		Read: func(string) (string, bool) { return "", false },
		Copied: func(path string) bool {
			inside, found := strings.CutPrefix(path, "/src/shop/")
			return found && !strings.HasPrefix(inside, ".scratch/") && !strings.HasPrefix(inside, "dist/")
		},
	}
}

func TestOnlyTheHeavyPieceOfAGitCommandIsSent(t *testing.T) {
	for _, c := range []routing.Pieces{
		{"git commit -qm wip && git log --oneline -1 && ", "pnpm test", ""},
		{"", "pnpm test", " && git add -A && git commit -m wip"},
		{"cd /src/shop; git add -A; ", "pnpm build && pnpm test 2>&1 | tail -5", "; git status"},
		{"git add -A && ", "pnpm build && pnpm test", " && git push"},
		{"git fetch\n", "pnpm build\necho built\npnpm test", "\ngit push"},
		{"git add -A; ", "pnpm test", "; echo \"exit $?\""},
		{"git fetch || ", "pnpm test", " || git push"},
		{"cat > src/a.ts <<'E'\nexport {}\nE\ngit add -A && ", "pnpm test", ""},
		{"git commit -F - <<'E' && ", "pnpm test", "\nfix: pnpm build\nE"},
		{"python3 - <<'E'\nopen('a')\nE\ngit add -A; ", "CI=1 pnpm test", ""},
		{"git add -A; ", "(cd web && pnpm test)", "; git push"},
		{"git add -A; ", "for t in test build; do pnpm $t; done", "; git push"},
		{"git fetch; ", "pnpm test > out.txt", "; tail out.txt"},
		{"", "pnpm test", " || { echo failed; exit 1; } && git push"},
		{"git commit -m \"$(cat <<'E'\nfix: it's done\nE\n)\" && ", "pnpm test", ""},
	} {
		command := c.Before + c.Sent + c.After
		d := routing.Decide(command, exampleSettings(t), checkoutWithIgnoredScratch())
		if d.Action != routing.Send || d.Pieces != c {
			t.Errorf("%q: got %s %q, want %q", command, d.Action, d.Pieces, c)
		}
	}
}

func TestACommandWhosePiecesNeedEachOtherGetsAdvice(t *testing.T) {
	for _, command := range []string{
		"pnpm build && pnpm publish",
		"pnpm build && git push && gh pr create --fill",
		"pnpm build && git add -f dist/app.js",
		"pnpm build && git add -A && cat dist/app.js",
		"pnpm build && git add -A && ./deploy",
		"pnpm build && git add -A && pnpm test",
		"git pull && pnpm install && pnpm test",
		"git submodule update --init && pnpm test",
		"export CI=1; git add -A; pnpm test",
		"V=1; git add -A; pnpm test",
		"set -o pipefail; git add -A; pnpm test | tail",
		"git add -A; pnpm test | tail; echo ${PIPESTATUS[0]}",
		"pnpm test & git add -A; wait",
		"(git add -A && pnpm test)",
		"if pnpm test; then git push; fi",
		"git add -A; pnpm test > /tmp/out.txt; tail /tmp/out.txt",
		"git add -A; pnpm test > \"$LOG\"",
		"git add -A; pnpm test | tee /tmp/out.txt",
		"echo '{}' > .scratch/a.json; git add -A; pnpm test",
		"git add -A; pnpm test --config=/tmp/a.json",
		"git add -A; pnpm test --config ~/a.json",
		"git add -A; cd web; pnpm build; cd api; pnpm test; git push",
		"git add -A; { pnpm test || exit 1; }; git push",
		"git fetch || pnpm build && pnpm test",
		"git fetch && pnpm build; pnpm test",
		"git add -A; pnpm test <<'E'\nx\nE",
		"cat > /tmp/t.sh <<'E'\npnpm test\nE\ngit add -A; pnpm build; bash /tmp/t.sh",
		"python3 .scratch/edit.py; git add -A; pnpm test",
	} {
		d := routing.Decide(command, exampleSettings(t), checkoutWithIgnoredScratch())
		if d.Action != routing.KeepLocalWithAdvice {
			t.Errorf("%q: got %s %q, want advice", command, d.Action, d.Pieces)
		}
	}
}

func TestAnAgentThatTakesOnlyWholeCallsGetsAdvice(t *testing.T) {
	place := checkoutWithIgnoredScratch()
	place.OnlyWholeCalls = true
	if d := routing.Decide("git add -A && pnpm test", exampleSettings(t), place); d.Action != routing.KeepLocalWithAdvice {
		t.Errorf("got %+v", d)
	}
}

func TestASplitCommandDoesTheSameInBash(t *testing.T) {
	bin := t.TempDir()
	for name, script := range map[string]string{
		"git":  "#!/bin/sh\necho \"git $*\"\n[ \"$1\" != \"$FAILS\" ]\n",
		"pnpm": "#!/bin/sh\necho \"pnpm $*\"\n[ \"$1\" != \"$FAILS\" ]\n",
		"ibx":  "#!/bin/bash\n[ \"$2\" = --b64 ] && exec bash -c \"$(echo \"$3\" | base64 -d)\"\nexec bash -c \"$2\"\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	inBash := func(command, fails string) string {
		cmd := exec.Command("bash", "-c", command+"\necho \"ended with $?\"")
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "FAILS="+fails)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%q: %v\n%s", command, err, out)
		}
		return string(out)
	}
	for _, command := range []string{
		"git add -A && pnpm test && git push",
		"git add -A; pnpm build && pnpm test; git push",
		"git add -A && pnpm build && pnpm test || git push",
		"git add -A || pnpm test && git push",
		"pnpm build || pnpm test && git push",
		"! pnpm test && git push",
		"pnpm test || { echo 'it failed'; false; } && git push",
		"git add -A\npnpm build\npnpm test | tail -1\ngit push",
		"git commit -F - <<'E' && pnpm test 'a b'\nfix: x\nE",
	} {
		d := routing.Decide(command, exampleSettings(t), routing.Place{})
		if d.Action != routing.Send {
			t.Errorf("%q: got %s, want it split", command, d.Action)
			continue
		}
		split := d.Pieces.Before + routing.Call(d.Pieces.Sent, "") + d.Pieces.After
		for _, fails := range []string{"none", "add", "build", "test", "push"} {
			if got, want := inBash(split, fails), inBash(command, fails); got != want {
				t.Errorf("%q with %s failing: split gave\n%swant\n%s", command, fails, got, want)
			}
		}
	}
}
