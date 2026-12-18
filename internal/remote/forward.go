package remote

import (
	"os/exec"
	"strconv"
)

const ForwardReady = "forwarding"

func (m Machine) Forward(port int) *exec.Cmd {
	p := strconv.Itoa(port)
	args := append(append([]string{}, sshOptions...),
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ControlMaster=no",
		"-o", "ControlPath=none",
		"-L", "127.0.0.1:"+p+":localhost:"+p,
		"--", m.Name, portable("echo "+ForwardReady+"; exec cat >/dev/null"))
	return exec.Command("ssh", args...)
}
