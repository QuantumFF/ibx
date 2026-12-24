package main

import (
	"context"
	"errors"
	"fmt"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/QuantumFF/ibx/internal/dashboard"
	"github.com/QuantumFF/ibx/internal/pairing"
	"github.com/QuantumFF/ibx/internal/service"
)

const (
	serviceUsage     = "usage: ibx service install [--port PORT] | ibx service remove | ibx service status | ibx service tailscale on|off"
	highestPort      = 65535
	replacedEvery    = 2 * time.Second
	finishesWithin   = time.Minute
	notRunningAdvice = "the dashboard isn't running. Run `ibx service install` to keep it running from now on"
)

func dashboardService() (service.Service, error) {
	return service.New(version, resolveDirs())
}

func runningService() (service.Service, error) {
	s, err := dashboardService()
	if err == nil && !s.Running() {
		err = errors.New(notRunningAdvice)
	}
	return s, err
}

func serviceCommand(args []string) error {
	s, err := dashboardService()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 1 && args[0] == "install":
		return printed(s.Install(0))
	case len(args) == 3 && args[0] == "install" && args[1] == "--port":
		port, err := strconv.Atoi(args[2])
		if err != nil || port < 1 || port > highestPort {
			return fmt.Errorf("%s is not a port", args[2])
		}
		return printed(s.Install(port))
	case len(args) == 1 && args[0] == "remove":
		return printed(s.Remove())
	case len(args) == 1 && args[0] == "status":
		return showService(s)
	case len(args) == 1 && args[0] == "run":
		return runService(s)
	case len(args) == 2 && args[0] == "tailscale" && args[1] == "on":
		return printed(s.TailscaleOn())
	case len(args) == 2 && args[0] == "tailscale" && args[1] == "off":
		return printed(s.TailscaleOff())
	}
	return errors.New(serviceUsage)
}

func showService(s service.Service) error {
	status, err := s.Status()
	if err != nil {
		return err
	}
	fmt.Printf("installed %s\nrunning %s\nthis computer %s\n", yesNo(status.Installed), yesNo(status.Running), status.Local)
	if status.Tailnet == "" {
		fmt.Println("tailnet off")
	} else {
		fmt.Printf("tailnet %s\n", status.Tailnet)
	}
	return nil
}

func yesNo(yes bool) string {
	if yes {
		return "yes"
	}
	return "no"
}

func runService(s service.Service) error {
	port, err := s.Port()
	if err != nil {
		return err
	}
	u, err := updater()
	if err != nil {
		return err
	}
	d := resolveDirs()
	server, err := dashboard.Listen(dashboard.On(d, u), dashboard.Options{
		Refresh: dashboard.Refresh, Host: s.Host(), Port: port, Version: version, Devices: pairing.NewStore(d.State), Tailnet: s.Tailnet,
	})
	if err != nil {
		return err
	}
	release, err := s.Hold()
	if err != nil {
		return err
	}
	defer release()
	asked, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	served := make(chan error, 1)
	go func() { served <- server.Serve() }()
	look := time.NewTicker(replacedEvery)
	defer look.Stop()
	for going := true; going; {
		select {
		case err := <-served:
			return err
		case <-asked.Done():
			going = false
		case <-look.C:
			going = !s.Replaced()
		}
	}
	finishing, cancel := context.WithTimeout(context.Background(), finishesWithin)
	defer cancel()
	return server.Stop(finishing)
}
