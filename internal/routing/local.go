package routing

import (
	"path"
	"slices"
	"strings"
)

const (
	changesGit = "changes git state"
	usesLogins = "uses your person's logins"
	runsAsRoot = "runs as root"
)

var loginTools = []string{
	"gh", "glab", "az", "azd", "gcloud", "aws", "ssh", "scp", "sftp", "op", "vercel", "netlify",
	"fly", "flyctl", "heroku", "kubectl", "helm", "terraform", "tofu", "wrangler", "firebase",
}

var registryCommands = []string{"publish", "unpublish", "login", "logout", "adduser", "whoami", "token", "owner", "deprecate", "dist-tag"}

var gitChanges = []string{
	"commit", "checkout", "switch", "rebase", "merge", "reset", "add", "rm", "mv", "restore",
	"cherry-pick", "revert", "clean", "am", "apply", "init", "gc", "prune", "update-ref",
	"filter-branch", "bisect", "pull", "push", "clone", "stage", "update-index", "read-tree",
	"checkout-index", "pack-refs", "repack", "fast-import", "maintenance",
}

var gitLogins = []string{"fetch", "ls-remote"}

var gitOptionsWithValue = []string{"-C", "-c", "--git-dir", "--work-tree", "--namespace", "--exec-path", "--config-env"}

func localOnly(args []string) (string, string) {
	name := path.Base(args[0])
	switch {
	case name == "sudo" || name == "doas":
		return name, runsAsRoot
	case slices.Contains(loginTools, name):
		return name, usesLogins
	case name == "npm" || name == "pnpm" || name == "yarn" || name == "bun":
		if len(args) > 1 && slices.Contains(registryCommands, args[1]) {
			return name + " " + args[1], usesLogins
		}
	case name == "docker" || name == "podman":
		if len(args) > 1 && slices.Contains([]string{"login", "logout", "push"}, args[1]) {
			return name + " " + args[1], usesLogins
		}
	case name == "git":
		return git(args[1:])
	}
	return "", ""
}

func git(args []string) (string, string) {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if slices.Contains(gitOptionsWithValue, args[0]) && len(args) > 1 {
			args = args[1:]
		}
		args = args[1:]
	}
	if len(args) == 0 {
		return "", ""
	}
	sub, rest := args[0], args[1:]
	name := "git " + sub
	switch {
	case slices.Contains(gitChanges, sub):
		return name, changesGit
	case slices.Contains(gitLogins, sub):
		return name, usesLogins
	case gitSubcommandChanges(sub, rest):
		return name, changesGit
	}
	return "", ""
}

func gitSubcommandChanges(sub string, rest []string) bool {
	first := ""
	if len(rest) > 0 {
		first = rest[0]
	}
	switch sub {
	case "stash":
		return !slices.Contains([]string{"list", "show"}, first)
	case "worktree", "sparse-checkout":
		return first != "" && first != "list"
	case "remote":
		return first != "" && !slices.Contains([]string{"-v", "--verbose", "show", "get-url"}, first)
	case "submodule":
		return first != "" && !slices.Contains([]string{"status", "summary", "foreach"}, first)
	case "notes":
		return first != "" && !slices.Contains([]string{"list", "show"}, first)
	case "reflog":
		return slices.Contains([]string{"expire", "delete"}, first)
	case "config":
		return configWrites(rest)
	case "branch", "tag":
		return refWrites(rest)
	case "symbolic-ref":
		return symbolicRefWrites(rest)
	case "replace":
		return replaceWrites(rest)
	}
	return false
}

func configWrites(args []string) bool {
	positional := 0
	for _, a := range args {
		switch {
		case slices.Contains([]string{"--get", "--get-all", "--get-regexp", "--list", "-l", "get", "list"}, a):
			return false
		case slices.Contains([]string{"--unset", "--unset-all", "--add", "--replace-all", "--remove-section", "--rename-section", "-e", "--edit", "set", "unset"}, a):
			return true
		case !strings.HasPrefix(a, "-"):
			positional++
		}
	}
	return positional >= 2
}

var refWriteOptions = []string{
	"-d", "-D", "--delete", "-m", "-M", "--move", "-c", "-C", "--copy", "-f", "--force",
	"-u", "--set-upstream-to", "--unset-upstream", "--edit-description",
}

var refListOptions = []string{"-l", "--list", "--contains", "--no-contains", "--merged", "--no-merged", "--points-at", "--show-current", "-n"}

func refWrites(args []string) bool {
	positional, listing := false, false
	for _, a := range args {
		option, _, _ := strings.Cut(a, "=")
		switch {
		case slices.Contains(refWriteOptions, option):
			return true
		case slices.Contains(refListOptions, option):
			listing = true
		case !strings.HasPrefix(a, "-"):
			positional = true
		}
	}
	return positional && !listing
}

func symbolicRefWrites(args []string) bool {
	positional := 0
	for _, a := range args {
		switch {
		case a == "-d" || a == "--delete":
			return true
		case !strings.HasPrefix(a, "-"):
			positional++
		}
	}
	return positional >= 2
}

func replaceWrites(args []string) bool {
	positional := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case slices.Contains([]string{"-d", "--delete", "-e", "--edit", "--graft", "--convert-graft-file"}, a):
			return true
		case a == "-l" || a == "--list":
			return false
		case a == "--format":
			i++
		case !strings.HasPrefix(a, "-"):
			positional = true
		}
	}
	return positional
}
