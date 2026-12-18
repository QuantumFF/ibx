package main_test

import (
	"os/exec"
	"strings"
	"testing"
)

var mayUseSockets = map[string]bool{
	"github.com/godbus/dbus/v5": true,
	"net":                       true,
	"net/url":                   true,
}

func TestIbxLinksNoCodeThatOpensNetworkConnections(t *testing.T) {
	t.Parallel()

	list := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}} {{join .Imports \" \"}}", "./cmd/ibx")
	list.Dir = repoRoot(t)
	list.Env = append(list.Environ(), "CGO_ENABLED=0", "GOOS=linux")
	out, err := list.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	linked := 0
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		pkg, imports := fields[0], fields[1:]
		linked++
		for _, imp := range imports {
			if (imp == "net" || imp == "crypto/tls" || strings.HasPrefix(imp, "net/")) && !mayUseSockets[pkg] {
				t.Errorf("%s imports %s; ibx reaches Machines only through the ssh it starts", pkg, imp)
			}
		}
	}
	if linked < 10 {
		t.Fatalf("go list found %d packages, want the whole graph of ./cmd/ibx", linked)
	}
}
