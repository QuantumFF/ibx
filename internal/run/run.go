package run

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"

	"github.com/QuantumFF/ibx/internal/checkoutsync"
	"github.com/QuantumFF/ibx/internal/dirs"
	"github.com/QuantumFF/ibx/internal/helper"
	"github.com/QuantumFF/ibx/internal/mirrors"
	"github.com/QuantumFF/ibx/internal/pool"
	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/remote"
	"github.com/QuantumFF/ibx/internal/report"
)

type Request struct {
	Command string
	Dir     string
	Dirs    dirs.Dirs
}

func Execute(req Request, stdout, stderr io.Writer) (int, error) {
	checkout, err := project.Find(req.Dir)
	if errors.Is(err, project.ErrNotACheckout) {
		report.Say(req.Dir + " is not inside a git repository, so this command ran here")
		return local(req, stdout, stderr)
	}
	if err != nil {
		return 0, err
	}
	m, err := choose(req.Dirs)
	if err != nil {
		return 0, err
	}
	helperPath, err := helper.Install(m, req.Dirs.Helpers)
	if err != nil {
		return 0, err
	}
	mirror := checkoutsync.MirrorPath(req.Dirs.Mirrors, checkout)
	gone, err := mirrors.Remember(req.Dirs.State, m.Name, mirrors.Sent{Checkout: checkout.Root, Mirror: mirror})
	if err != nil {
		return 0, err
	}
	if err := checkoutsync.Push(m, checkout, mirror, helper.RsyncPath(helperPath, mirror)); err != nil {
		return 0, err
	}
	result, err := helper.Start(m, helperPath, helper.Request{
		Run:     newID(),
		Part:    0,
		Dir:     path.Join(mirror, checkout.Subfolder),
		Command: req.Command,
		Mirror:  mirror,
		Gone:    gone,
	}, stdout, stderr)
	if err != nil {
		return 0, err
	}
	if result.Tidying != "" {
		report.Say("deleting old Mirrors on " + m.Name + ": " + result.Tidying)
	}
	if err := mirrors.Forget(req.Dirs.State, m.Name, result.Forgotten); err != nil {
		report.Say(err.Error())
	}
	return result.ExitCode, nil
}

func choose(d dirs.Dirs) (remote.Machine, error) {
	p, err := pool.Load(d.Config)
	if err != nil {
		return remote.Machine{}, err
	}
	if len(p.Machines) == 0 {
		return remote.Machine{}, errors.New("the Pool has no Machines yet; add one with `ibx machine add NAME`")
	}
	return remote.Machine{Name: p.Machines[0].Name}, nil
}

func local(req Request, stdout, stderr io.Writer) (int, error) {
	cmd := exec.Command("bash", "-c", req.Command)
	cmd.Dir = req.Dir
	cmd.Stdin = os.Stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	code, err := helper.ExitCode(cmd.Run())
	if err != nil {
		return 0, fmt.Errorf("running the command here: %w", err)
	}
	return code, nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
