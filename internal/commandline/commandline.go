package commandline

import (
	"path"
	"slices"
	"strings"
)

const maxSteps = 16

func Forms(args []string) [][]string {
	var forms [][]string
	for len(args) > 0 && len(forms) < maxSteps {
		forms = append(forms, args)
		next := Next(args)
		if slices.Equal(next, args) {
			break
		}
		args = next
	}
	return forms
}

func Next(args []string) []string {
	if len(args) == 0 {
		return args
	}
	rest := args[1:]
	switch path.Base(args[0]) {
	case "env":
		for len(rest) > 0 && (strings.Contains(rest[0], "=") || strings.HasPrefix(rest[0], "-")) {
			if rest[0] == "-u" || rest[0] == "-C" || rest[0] == "-S" {
				rest = rest[min(1, len(rest)-1):]
			}
			rest = rest[1:]
		}
		return rest
	case "timeout":
		rest = skipOptions(rest, "-s", "-k", "--signal", "--kill-after")
		if len(rest) > 0 {
			rest = rest[1:]
		}
		return rest
	case "nice":
		return skipOptions(rest, "-n")
	case "nohup", "setsid", "command", "exec", "time", "stdbuf", "chrt", "ionice", "corepack":
		for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
			rest = rest[1:]
		}
		return rest
	case "npx", "pnpx", "bunx":
		return endOfOptions(skipOptions(rest, "-p", "--package", "--call", "-c", "--node-options", "--userconfig", "--cache"))
	case "pnpm":
		return pnpm(rest)
	case "npm":
		return npm(rest)
	case "yarn":
		return yarn(rest)
	case "bun":
		return bun(rest)
	}
	if sources(args) {
		return rest
	}
	if call := scriptCall(args); len(call) > 0 {
		return call
	}
	if inFolder, found := strings.CutPrefix(args[0], "./"); found && inFolder != "" {
		return append([]string{inFolder}, rest...)
	}
	return args
}

var pnpmValues = []string{
	"--filter", "-F", "--filter-prod", "--dir", "-C", "--workspace-concurrency", "--reporter", "--loglevel",
	"--test-pattern", "--changed-files-ignore-pattern", "--resume-from", "--package", "--config", "--sort",
}

var pnpmOwnCommands = []string{
	"add", "install", "i", "install-test", "it", "update", "up", "upgrade", "remove", "rm", "uninstall", "un",
	"link", "ln", "unlink", "import", "rebuild", "rb", "prune", "fetch", "dedupe", "patch", "patch-commit",
	"patch-remove", "audit", "list", "ls", "ll", "la", "outdated", "why", "licenses", "publish", "pack", "store",
	"root", "bin", "config", "c", "get", "set", "init", "create", "env", "setup", "server", "deploy", "doctor",
	"help", "self-update", "approve-builds", "ignored-builds", "login", "logout", "adduser", "whoami", "owner",
	"dist-tag", "deprecate", "unpublish", "token", "test", "t", "tst", "start", "restart", "stop", "recursive",
	"multi", "m",
}

func pnpm(rest []string) []string {
	if stripped := skipOptions(rest, pnpmValues...); len(stripped) != len(rest) {
		return append([]string{"pnpm"}, stripped...)
	}
	if len(rest) == 0 {
		return append([]string{"pnpm"}, rest...)
	}
	switch rest[0] {
	case "run", "run-script":
		return append([]string{"pnpm"}, skipOptions(rest[1:], pnpmValues...)...)
	case "exec", "dlx":
		return endOfOptions(skipOptions(rest[1:], pnpmValues...))
	}
	if slices.Contains(pnpmOwnCommands, rest[0]) {
		return append([]string{"pnpm"}, rest...)
	}
	return rest
}

var npmValues = []string{"--workspace", "-w", "--prefix", "-C", "--loglevel", "--userconfig", "--cache", "--registry", "--package", "-p", "--call", "-c"}

func npm(rest []string) []string {
	if stripped := skipOptions(rest, npmValues...); len(stripped) != len(rest) {
		return append([]string{"npm"}, stripped...)
	}
	if len(rest) == 0 {
		return append([]string{"npm"}, rest...)
	}
	switch rest[0] {
	case "run-script", "rum", "urn":
		return append([]string{"npm", "run"}, rest[1:]...)
	case "run":
		if stripped := skipOptions(rest[1:], npmValues...); len(stripped) != len(rest)-1 {
			return append([]string{"npm", "run"}, stripped...)
		}
	case "exec", "x":
		return endOfOptions(skipOptions(rest[1:], npmValues...))
	}
	return append([]string{"npm"}, rest...)
}

var yarnOwnCommands = []string{
	"add", "install", "remove", "up", "upgrade", "upgrade-interactive", "why", "info", "init", "npm", "pack",
	"plugin", "config", "cache", "set", "version", "constraints", "link", "unlink", "patch", "patch-commit",
	"rebuild", "node", "bin", "explain", "dedupe", "workspaces", "publish", "login", "logout", "test", "start",
	"global", "import", "licenses", "list", "outdated", "owner", "policies", "tag", "team", "audit", "autoclean",
	"check", "generate-lock-entry", "help",
}

func yarn(rest []string) []string {
	if stripped := skipOptions(rest, "--cwd"); len(stripped) != len(rest) {
		return append([]string{"yarn"}, stripped...)
	}
	if len(rest) == 0 {
		return append([]string{"yarn"}, rest...)
	}
	switch rest[0] {
	case "workspace":
		if len(rest) < 2 {
			return append([]string{"yarn"}, rest...)
		}
		return append([]string{"yarn"}, rest[2:]...)
	case "run":
		return append([]string{"yarn"}, skipOptions(rest[1:])...)
	case "exec", "dlx":
		return endOfOptions(skipOptions(rest[1:], "-p", "--package"))
	}
	if slices.Contains(yarnOwnCommands, rest[0]) {
		return append([]string{"yarn"}, rest...)
	}
	return rest
}

func bun(rest []string) []string {
	if stripped := skipOptions(rest, "--cwd", "--filter", "-F", "--config", "-c"); len(stripped) != len(rest) {
		return append([]string{"bun"}, stripped...)
	}
	if len(rest) == 0 {
		return append([]string{"bun"}, rest...)
	}
	switch rest[0] {
	case "run":
		return append([]string{"bun"}, skipOptions(rest[1:], "--cwd", "--filter", "-F")...)
	case "x":
		return endOfOptions(skipOptions(rest[1:], "-p", "--package"))
	}
	return append([]string{"bun"}, rest...)
}

func skipOptions(rest []string, withValue ...string) []string {
	for len(rest) > 0 && strings.HasPrefix(rest[0], "-") && rest[0] != "--" {
		if slices.Contains(withValue, rest[0]) && len(rest) > 1 {
			rest = rest[1:]
		}
		rest = rest[1:]
	}
	return rest
}

func endOfOptions(rest []string) []string {
	if len(rest) > 0 && rest[0] == "--" {
		return rest[1:]
	}
	return rest
}
