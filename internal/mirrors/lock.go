package mirrors

import (
	"errors"
	"os"
	"syscall"
)

type lock struct {
	file *os.File
}

func acquire(path string, how int) (lock, bool, error) {
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return lock{}, false, err
		}
		if err := syscall.Flock(int(f.Fd()), how); err != nil {
			_ = f.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) {
				return lock{}, false, nil
			}
			return lock{}, false, err
		}
		if sameFile(f, path) {
			return lock{file: f}, true, nil
		}
		_ = f.Close()
	}
}

func sameFile(f *os.File, path string) bool {
	held, err := f.Stat()
	if err != nil {
		return false
	}
	named, err := os.Stat(path)
	if err != nil {
		return false
	}
	return os.SameFile(held, named)
}

func (l lock) release() {
	_ = l.file.Close()
}
