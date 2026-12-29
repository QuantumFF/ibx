package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/QuantumFF/ibx/internal/answers"
	"github.com/QuantumFF/ibx/internal/commandline"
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
	s, err := runningService()
	if err != nil {
		if open && !terminal.Is(os.Stdin) {
			_ = exec.Command("notify-send", "ibx dashboard", err.Error()).Run()
		}
		return err
	}
	link, _, err := s.Addresses()
	if err != nil {
		return err
	}
	person := terminal.Is(os.Stdin)
	if person {
		if link, err = pairingLink(link); err != nil {
			return err
		}
		fmt.Printf("Open the dashboard at %s\nThe link pairs one browser on this computer, and works once in the next 5 minutes.\n", link)
	} else {
		fmt.Printf("Open the dashboard at %s\nA browser that isn't paired yet needs the link that `ibx dashboard` prints in a terminal.\n", link)
	}
	if (open || person) && (os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "") {
		if opener, err := exec.LookPath("xdg-open"); err == nil {
			browser := exec.Command(opener, link)
			browser.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
			return browser.Start()
		}
	}
	return nil
}

func showStatus() error {
	machines, err := run.Status(resolveDirs(), answers.InFull)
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
