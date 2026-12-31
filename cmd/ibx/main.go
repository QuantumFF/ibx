package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/report"
	"github.com/QuantumFF/ibx/internal/routing"
	"github.com/QuantumFF/ibx/internal/run"
)

var version = dirs.DevelopmentVersion

const usage = "usage: ibx run COMMAND | ibx serve PORT COMMAND | ibx status | ibx dashboard [--open|--install-launcher|--remove-launcher] | ibx pair | ibx service install [--port PORT]|remove|status | ibx service tailscale on|off | ibx runs | ibx stop RUN | ibx output RUN | ibx queue | ibx queue move RUN POSITION | ibx machine add NAME | ibx machine suggest | ibx machine remove [--forget] NAME | ibx machine list | ibx machine settings|pause|resume NAME | ibx machine set NAME SETTING VALUE | ibx machine env NAME | ibx machine env set NAME < FILE | ibx log | ibx dirs | ibx settings | ibx project on|off|status|save | ibx setup share NAME | ibx setup retry | ibx approvals | ibx approve NAME | ibx sudo password|forget MACHINE | ibx permission allow|withdraw MACHINE | ibx permission list | ibx secret set|delete NAME | ibx secret list | ibx route | ibx routing on|off|status|replay | ibx hook AGENT | ibx hook install AGENT | ibx hook remove AGENT | ibx update [auto on|auto off|rollback|status] | ibx version"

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
	case len(args) == 1 && args[0] == "status":
		if err := showStatus(); err != nil {
			report.Fail(err.Error())
		}
	case len(args) >= 1 && args[0] == "dashboard":
		if err := dashboardCommand(args[1:]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 1 && args[0] == "pair":
		if err := pairDevice(); err != nil {
			report.Fail(err.Error())
		}
	case len(args) >= 1 && args[0] == "service":
		if err := serviceCommand(args[1:]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 1 && args[0] == "runs":
		if err := run.List(resolveDirs(), os.Stdout); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 2 && args[0] == "stop":
		if err := run.Stop(resolveDirs(), args[1]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) == 2 && args[0] == "output":
		if err := showOutput(args[1]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) >= 1 && args[0] == "queue":
		if err := queueCommand(args[1:]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) >= 1 && args[0] == "machine":
		if err := machineCommand(args[1:]); err != nil {
			report.Fail(err.Error())
		}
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
	case len(args) >= 2 && args[0] == "hook":
		if err := hookCommand(args[1:]); err != nil {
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
	case len(args) >= 1 && args[0] == "setup":
		if err := setupCommand(args[1:]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) >= 1 && args[0] == "sudo":
		if err := sudoCommand(args[1:]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) >= 1 && args[0] == "secret":
		if err := secretCommand(args[1:]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) >= 1 && args[0] == "permission":
		if err := permissionCommand(args[1:]); err != nil {
			report.Fail(err.Error())
		}
	case len(args) >= 1 && args[0] == "update":
		if err := updateCommand(args[1:]); err != nil {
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

func runCommand(args []string, port int) {
	call, err := routing.ParseCall(args)
	if err != nil {
		report.Fail(err.Error())
	}
	if call.Agent == "" {
		call.Agent = os.Getenv("IBX_AGENT")
	}
	dir, err := filepath.Abs(call.Checkout)
	if err != nil {
		report.Fail(err.Error())
	}
	code, err := run.Execute(run.Request{Command: call.Command, Dir: dir, Agent: call.Agent, Sandboxed: call.Sandboxed, Port: port, Dirs: resolveDirs()}, os.Stdout, os.Stderr)
	if err != nil {
		report.Fail(run.Explain(err))
	}
	os.Exit(code)
}
