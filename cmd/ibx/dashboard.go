package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/QuantumFF/ibx/internal/commandline"
	"github.com/QuantumFF/ibx/internal/dashboard"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/launcher"
	"github.com/QuantumFF/ibx/internal/run"
	"github.com/QuantumFF/ibx/internal/session"
	"github.com/QuantumFF/ibx/internal/terminal"
)

const dashboardUsage = "usage: ibx dashboard [--open] | ibx dashboard --install-launcher | ibx dashboard --remove-launcher"

func dashboardCommand(args []string) error {
	switch {
	case len(args) == 0:
		return showDashboard(false)
	case len(args) == 1 && args[0] == "--open":
		return showDashboard(true)
	case len(args) == 1 && args[0] == "--install-launcher":
		return installLauncher()
	case len(args) == 1 && args[0] == "--remove-launcher":
		return removeLauncher()
	}
	return errors.New(dashboardUsage)
}

func dashboardLauncher() launcher.Launcher {
	name := "ibx dashboard"
	if version == dirs.DevelopmentVersion {
		name += " (development build)"
	}
	return launcher.Launcher{Entry: resolveDirs().Launcher, Name: name}
}

func installLauncher() error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	l := dashboardLauncher()
	if err := l.Install(program, "dashboard", "--open"); err != nil {
		return err
	}
	fmt.Printf("Wrote the launcher entry %s\nand its icon %s\nIt starts %s dashboard --open.\n", l.Entry, l.Icon(), program)
	return nil
}

func removeLauncher() error {
	l := dashboardLauncher()
	if err := l.Remove(); err != nil {
		return err
	}
	fmt.Printf("Removed the launcher entry %s\nand its icon %s\n", l.Entry, l.Icon())
	return nil
}

func showDashboard(open bool) error {
	options := dashboard.Defaults
	options.Approve = terminal.Is(os.Stdin)
	u, err := updater()
	if err != nil {
		return err
	}
	s, err := dashboard.Listen(dashboard.On(resolveDirs(), u), options)
	if err != nil {
		return err
	}
	fmt.Printf("Open the dashboard at %s\nIt stops a few seconds after you close the page.\n", s.Link())
	if (open || options.Approve) && (os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "") {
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
		for _, c := range m.Local() {
			fmt.Println(strings.Join([]string{"", "outside ibx", commandline.Title(c.Command), session.Name(c.Session), c.Dir, run.Using(c), c.Reason}, "\t"))
		}
	}
	return nil
}
