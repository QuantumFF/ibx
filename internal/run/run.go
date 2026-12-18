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
	h, err := install(m, req.Dirs)
	if err != nil {
		return 0, err
	}
	mirror := checkoutsync.MirrorPath(req.Dirs.Mirrors, checkout)
	if err := checkoutsync.Push(m, checkout, mirror); err != nil {
		return 0, err
	}
	id := newID()
	if isTerminal(os.Stdin) {
		defer stopOnInterrupt(h, id)()
	}
	result, err := h.Start(helper.Request{
		Run:     id,
		Part:    0,
		Dir:     path.Join(mirror, checkout.Subfolder),
		Command: req.Command,
	}, stdout, stderr)
	if err != nil {
		return 0, err
	}
	switch result.Ending {
	case helper.Stopped:
		report.Say("the Run " + id + " was stopped with `ibx stop`")
	case helper.Unattended:
		report.Say(fmt.Sprintf("nobody was waiting for the Run %s for %s, so the Machine %s stopped it", id, result.UnattendedLimit, m.Name))
	}
	return result.ExitCode, nil
}

func install(m remote.Machine, d dirs.Dirs) (helper.Helper, error) {
	path, err := helper.Install(m, d.Helpers)
	if err != nil {
		return helper.Helper{}, err
	}
	return helper.Helper{Machine: m, Path: path, State: d.Machine}, nil
}

func choose(d dirs.Dirs) (remote.Machine, error) {
	machines, err := machines(d)
	if err != nil {
		return remote.Machine{}, err
	}
	return machines[0], nil
}

func machines(d dirs.Dirs) ([]remote.Machine, error) {
	p, err := pool.Load(d.Config)
	if err != nil {
		return nil, err
	}
	if len(p.Machines) == 0 {
		return nil, errors.New("the Pool has no Machines yet; add one with `ibx machine add NAME`")
	}
	machines := make([]remote.Machine, len(p.Machines))
	for i, m := range p.Machines {
		machines[i] = remote.Machine{Name: m.Name}
	}
	return machines, nil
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
