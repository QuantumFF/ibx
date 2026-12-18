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

var gitScratch = []string{
	"--exclude=/objects/incoming-*/",
	"--exclude=/objects/tmp_objdir-*/",
	"--exclude=/objects/pack/tmp_*",
	"--exclude=/objects/pack/.tmp-*",
	"--exclude=tmp_obj_*",
	"--exclude=*.lock",
}

func MirrorPath(mirrors string, c project.Checkout) string {
	return path.Join(mirrors, c.Root)
}

func Push(m remote.Machine, c project.Checkout, mirrors string) error {
	if err := pushGit(m, c, mirrors); err != nil {
		return err
	}
	list := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	list.Dir = c.Root
	files, err := list.Output()
	if err != nil {
		return fmt.Errorf("listing the files of %s: %w", c.Root, err)
	}
	rsync := exec.Command("rsync",
		"--archive", "--from0", "--files-from=-", "--delete-missing-args", "--mkpath",
		"--rsh", m.RsyncShell(),
		c.Root+"/", m.RsyncPath(MirrorPath(mirrors, c)+"/"))
	rsync.Stdin = bytes.NewReader(files)
	return copied(rsync, m, c.Root)
}

func pushGit(m remote.Machine, c project.Checkout, mirrors string) error {
	args := append([]string{"--archive", "--delete", "--mkpath", "--rsh", m.RsyncShell()}, gitScratch...)
	args = append(args, c.CommonDir+"/", m.RsyncPath(path.Join(mirrors, c.CommonDir)+"/"))
	return copied(exec.Command("rsync", args...), m, c.CommonDir)
}

func copied(rsync *exec.Cmd, m remote.Machine, what string) error {
	var stderr bytes.Buffer
	rsync.Stderr = &stderr
	err := rsync.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit) && exit.ExitCode() == rsyncVanished:
		return nil
	}
	return fmt.Errorf("copying %s to the Machine %s: %w\n%s", what, m.Name, err, strings.TrimSpace(stderr.String()))
}
