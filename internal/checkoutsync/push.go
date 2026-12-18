package checkoutsync

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/QuantumFF/ibx/internal/project"
	"github.com/QuantumFF/ibx/internal/remote"
)

const rsyncVanished = 24

func MirrorPath(mirrors string, c project.Checkout) string {
	return path.Join(mirrors, c.Root)
}

func Push(t Target) error {
	b, unlock, err := lockBase(t)
	if err != nil {
		return err
	}
	defer unlock()
	list, err := listCheckout(t.Checkout.Root)
	if err != nil {
		return err
	}
	listed := make(map[string]bool, len(list))
	var changed, unchanged []string
	for _, p := range list {
		listed[p] = true
		cached, known := b.Files[p]
		v, s, err := senderVersion(filepath.Join(t.Checkout.Root, p), cached)
		if err != nil {
			return err
		}
		switch {
		case v == "":
			changed = append(changed, p)
			delete(b.Files, p)
		case known && cached.Version == v:
			unchanged = append(unchanged, p)
			cached.Seen, cached.SeenVersion = s, v
			b.Files[p] = cached
		default:
			changed = append(changed, p)
			b.Files[p] = entry{Version: v, Mirror: s.mirror(p), Seen: s, SeenVersion: v}
		}
	}
	for p, cached := range b.Files {
		if listed[p] {
			continue
		}
		v, _, err := senderVersion(filepath.Join(t.Checkout.Root, p), cached)
		if err != nil {
			return err
		}
		if v == "" {
			changed = append(changed, p)
			delete(b.Files, p)
		}
	}
	if err := copyToMirror(t, changed, "--delete-missing-args"); err != nil {
		return err
	}
	if err := copyToMirror(t, unchanged, "--ignore-existing"); err != nil {
		return err
	}
	return b.save()
}

func listCheckout(root string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("listing the files of %s: %w", root, err)
	}
	var list []string
	for p := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if p != "" && !IsConflictCopy(p) {
			list = append(list, p)
		}
	}
	return list, nil
}

func copyToMirror(t Target, files []string, option string) error {
	if len(files) == 0 {
		return nil
	}
	return rsync(t.Machine, files, "copying "+t.Checkout.Root+" to the Machine "+t.Machine.Name,
		option, "--mkpath", t.Checkout.Root+"/", t.Machine.RsyncPath(t.Mirror+"/"))
}

func rsync(m remote.Machine, files []string, doing string, args ...string) error {
	cmd := exec.Command("rsync", append([]string{"--archive", "--from0", "--files-from=-", "--rsh", m.RsyncShell()}, args...)...)
	cmd.Stdin = strings.NewReader(strings.Join(files, "\x00") + "\x00")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit) && exit.ExitCode() == rsyncVanished:
		return nil
	}
	return fmt.Errorf("%s: %w\n%s", doing, err, strings.TrimSpace(stderr.String()))
}
