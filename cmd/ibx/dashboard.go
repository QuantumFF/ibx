package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/QuantumFF/ibx/internal/dashboard"
	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/terminal"
)

func showDashboard() error {
	options := dashboard.Defaults
	options.Approve = terminal.Is(os.Stdin)
	s, err := dashboard.Listen(dashboard.On(resolveDirs()), options)
	if err != nil {
		return err
	}
	fmt.Printf("Open the dashboard at %s\nIt stops a few seconds after you close the page.\n", s.Link())
	if terminal.Is(os.Stdin) && (os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "") {
		if opener, err := exec.LookPath("xdg-open"); err == nil {
			_ = exec.Command(opener, s.Link()).Start()
		}
	}
	return s.Serve()
}

func showStatus() error {
	machines, err := run.Status(resolveDirs())
	if err != nil {
		return err
	}
	for _, m := range machines {
		fmt.Println(strings.Join([]string{m.Name, m.State, m.Load()}, "\t"))
		for _, r := range m.Current() {
			fmt.Println(strings.Join([]string{"", r.Run, r.Command, r.Reason}, "\t"))
		}
	}
	return nil
}
