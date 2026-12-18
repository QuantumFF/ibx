package checkoutsync

import "strings"

var dependencyFolders = map[string]bool{
	"node_modules": true,
	".venv":        true,
	".pnpm-store":  true,
}

func isDependencyFolder(name string) bool {
	return dependencyFolders[name]
}

func inDependencyFolder(p string) bool {
	for segment := range strings.SplitSeq(p, "/") {
		if dependencyFolders[segment] {
			return true
		}
	}
	return false
}

func dependencyExcludes() []string {
	var args []string
	for name := range dependencyFolders {
		args = append(args, "--exclude="+name+"/")
	}
	return args
}
