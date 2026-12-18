package main

import (
	"fmt"
	"os"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/pool"
	"github.com/QuantumFF/ibx/internal/report"
	"github.com/QuantumFF/ibx/internal/routing"
	"github.com/QuantumFF/ibx/internal/run"
)

var version = dirs.DevelopmentVersion

const usage = "usage: ibx run COMMAND | ibx serve PORT COMMAND | ibx runs | ibx stop RUN | ibx machine add NAME | ibx machine list | ibx log | ibx dirs | ibx settings | ibx project on|off|status|save | ibx approvals | ibx approve NAME | ibx permission allow|withdraw MACHINE | ibx permission list | ibx route | ibx hook install|remove antigravity | ibx routing on|off|status|replay | ibx version"

func main() {
	args := os.Args[1:]
	if len(args) != 1 || args[0] != "helper" {
		noticeWSL()
	}
	switch {
	case len(args) == 1 && args[0] == "version":
		fmt.Println("ibx", version)
	case len(args) == 1 && args[0] == "dirs":
		d := resolveDirs()
		fmt.Printf("config %s\nstate %s\nmirrors %s\nhelpers %s\n", d.Config, d.State, d.Mirrors, d.Helpers)
	case len(args) == 2 && args[0] == "helper" && args[1] == "scan":
		if err := checkoutsync.ServeScan(os.Stdin, os.Stdout); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 2 && args[0] == "helper" && args[1] == "remove":
		if err := checkoutsync.ServeRemove(os.Stdin); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 2 && args[0] == "helper" && args[1] == "probe":
		if err := checkoutsync.ServeProbe(resolveDirs().Machine, os.Stdin, os.Stdout); err != nil {
			report.Fail(err.Error())
		}
	case len(args) >= 4 && args[0] == "helper" && args[1] == "hold":
		code, err := helper.Hold(resolveDirs().Machine, args[2], args[3:])
		if err != nil {
			report.Fail(err.Error())
		}
		os.Exit(code)
	case len(args) >= 1 && args[0] == "helper":
		if err := helper.Main(args[1:], os.Stdin, os.Stdout); err != nil {
			report.Fail(err.Error())
		}
	case len(args) >= 2 && args[0] == "run":
		runCommand(args[1:], 0)
	case len(args) >= 3 && args[0] == "serve":
		runCommand(args[2:], port(args[1]))
	case len(args) == 1 && args[0] == "runs":
		if err := run.List(resolveDirs(), os.Stdout); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 2 && args[0] == "stop":
		if err := run.Stop(resolveDirs(), args[1]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 3 && args[0] == "machine" && args[1] == "add":
		addMachine(args[2])
	case len(args) == 2 && args[0] == "machine" && args[1] == "list":
		listMachines()
	case len(args) >= 1 && args[0] == "log":
		if err := showLog(args[1:]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 1 && args[0] == "settings":
		if err := printSettings(); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 1 && args[0] == "approvals":
		if err := listApprovals(); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 2 && args[0] == "approve":
		if err := approve(args[1]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 1 && args[0] == "route":
		if err := routeCommand(); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 2 && args[0] == "hook" && args[1] == "antigravity":
		if err := antigravityHook(); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 3 && args[0] == "hook" && (args[1] == "install" || args[1] == "remove"):
		if err := hookCommand(args[1], args[2]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) >= 1 && args[0] == "routing":
		if err := routingCommand(args[1:]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 2 && args[0] == "project":
		if err := projectCommand(args[1]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) >= 1 && args[0] == "permission":
		if err := permissionCommand(args[1:]); err != nil {
			report.Fail(err.Error())
		}
	default:
		report.Fail(usage)
	}
}

func resolveDirs() dirs.Dirs {
	d, err := dirs.Resolve(version, os.Getenv)
	if err != nil {
		report.Fail(err.Error())
	}
	return d
}

func addMachine(name string) {
	added, err := pool.Add(resolveDirs().Config, name)
	if err != nil {
		report.Fail(err.Error())
	}
	if !added {
		report.Say(name + " is already in the Pool")
	}
}

func listMachines() {
	p, err := pool.Load(resolveDirs().Config)
	if err != nil {
		report.Fail(err.Error())
	}
	for _, m := range p.Machines {
		fmt.Println(m.Name)
	}
}

func runCommand(args []string, port int) {
	command, agent, err := routing.ParseCall(args)
	if err != nil {
		report.Fail(err.Error())
	}
	if agent == "" {
		agent = os.Getenv("IBX_AGENT")
	}
	dir, err := os.Getwd()
	if err != nil {
		report.Fail(err.Error())
	}
	code, err := run.Execute(run.Request{Command: command, Dir: dir, Agent: agent, Port: port, Dirs: resolveDirs()}, os.Stdout, os.Stderr)
	if err != nil {
		report.Fail(err.Error())
	}
	os.Exit(code)
}
