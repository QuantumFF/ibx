package main_test

import (
	"os/exec"
	"strings"
	"testing"
)

var mayUseSockets = map[string]bool{
	"github.com/godbus/dbus/v5":                   true,
	"github.com/QuantumFF/ibx/internal/dashboard": true,
}

func TestIbxLinksNoCodeThatOpensNetworkConnections(t *testing.T) {
	t.Parallel()

	list := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}} {{.Standard}} {{join .Imports \" \"}}", "./cmd/ibx")
	list.Dir = repoRoot(t)
	list.Env = append(list.Environ(), "CGO_ENABLED=0", "GOOS=linux")
	out, err := list.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	reachesNetwork := map[string]bool{}
	var own [][]string
	linked := 0
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		pkg, standard, imports := fields[0], fields[1] == "true", fields[2:]
		linked++
		if !standard {
			own = append(own, fields)
			continue
		}
		reaches := pkg == "net" || pkg == "crypto/tls" || strings.HasPrefix(pkg, "net/")
		for _, imp := range imports {
			reaches = reaches || reachesNetwork[imp]
		}
		reachesNetwork[pkg] = reaches
	}
	for _, fields := range own {
		pkg, imports := fields[0], fields[2:]
		for _, imp := range imports {
			if reachesNetwork[imp] && !mayUseSockets[pkg] {
				t.Errorf("%s imports %s, which can open network connections; ibx reaches Machines only through the ssh it starts", pkg, imp)
			}
		}
	}
	if linked < 10 {
		t.Fatalf("go list found %d packages, want the whole graph of ./cmd/ibx", linked)
	}
}
