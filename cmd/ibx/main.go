package main

import (
	"fmt"
	"os"
)

var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println("ibx", version)
		return
	}
	fmt.Fprintln(os.Stderr, "ibx: only `ibx version` works so far")
	os.Exit(2)
}
