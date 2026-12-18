package checkoutsync

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"strings"

	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/remote"
)

const rsyncVanished = 24

func MirrorPath(mirrors string, c project.Checkout) string {
	return path.Join(mirrors, c.Root)
}

func Push(m remote.Machine, c project.Checkout, mirror, rsyncPath string) error {
	list := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	list.Dir = c.Root
	files, err := list.Output()
	if err != nil {
		return fmt.Errorf("listing the files of %s: %w", c.Root, err)
	}
	rsync := exec.Command("rsync",
		"--archive", "--from0", "--files-from=-", "--delete-missing-args", "--mkpath",
		"--rsh", m.RsyncShell(),
		"--rsync-path", rsyncPath,
		c.Root+"/", m.RsyncPath(mirror+"/"))
	rsync.Stdin = bytes.NewReader(files)
	var stderr bytes.Buffer
	rsync.Stderr = &stderr
	err = rsync.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit) && exit.ExitCode() == rsyncVanished:
		return nil
	}
	return fmt.Errorf("copying %s to the Machine %s: %w\n%s", c.Root, m.Name, err, strings.TrimSpace(stderr.String()))
}
