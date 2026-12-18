package main

import (
	"fmt"
	"os"

	"github.com/QuantumFF/ibx/internal/dirs"
)

var version = dirs.DevelopmentVersion

func main() {
	switch {
	case len(os.Args) == 2 && os.Args[1] == "version":
		fmt.Println("ibx", version)
	case len(os.Args) == 2 && os.Args[1] == "dirs":
		d, err := dirs.Resolve(version, os.Getenv)
		if err != nil {
			fail(err.Error())
		}
		fmt.Printf("config %s\nstate %s\nmirrors %s\n", d.Config, d.State, d.Mirrors)
	case len(os.Args) == 2 && os.Args[1] == "settings":
		if err := printSettings(); err != nil {
			fail(err.Error())
		}
	default:
		fail("only `ibx version`, `ibx dirs` and `ibx settings` work so far")
	}
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, "ibx:", message)
	os.Exit(2)
}
