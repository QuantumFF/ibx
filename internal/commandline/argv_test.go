package commandline_test

import (
	"testing"

	"github.com/QuantumFF/ibx/internal/commandline"
)

func TestFromArgsNamesTheProgramAPersonWouldType(t *testing.T) {
	for want, args := range map[string][]string{
		"pnpm exec playwright test --workers=6": {"/opt/node/bin/node", "/opt/node/bin/pnpm", "exec", "playwright", "test", "--workers=6"},
		"playwright test":                       {"node", "/repo/node_modules/playwright.js", "test"},
		"node apps/web/e2e/server.ts":           {"/opt/node/bin/node", "apps/web/e2e/server.ts"},
		"python3 -m pytest":                     {"/usr/bin/python3", "-m", "pytest"},
		"java GradleDaemon":                     {"/usr/lib/jvm/bin/java", "-Xmx4g", "-cp", "/x/gradle.jar", "org.gradle.launcher.daemon.bootstrap.GradleDaemon", "9.9.0"},
		"go test -run 'A|B' ./...":              {"go", "test", "-run", "A|B", "./..."},
		"npm run dev":                           {"npm run dev"},
		"":                                      {},
	} {
		if got := commandline.FromArgs(args); got != want {
			t.Errorf("FromArgs(%q) = %q, want %q", args, got, want)
		}
	}
}

func TestShellScriptIsWhatFollowsC(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"/bin/bash", "-c", "make test"}, "make test"},
		{[]string{"bash", "-lc", "make test"}, "make test"},
		{[]string{"bash", "-l", "-c", "make test", "name"}, "make test"},
		{[]string{"bash", "scripts/check"}, ""},
		{[]string{"bash", "-c"}, ""},
		{[]string{"make", "-c", "x"}, ""},
	} {
		if got, found := commandline.ShellScript(c.args); got != c.want || found != (c.want != "") {
			t.Errorf("ShellScript(%q) = %q, want %q", c.args, got, c.want)
		}
	}
}
