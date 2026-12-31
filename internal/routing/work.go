package routing

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/QuantumFF/ibx/internal/project"
)

type work struct {
	start     string
	checkouts []project.Checkout
	folders   []string
}

func findWork(req Request) (work, error) {
	var w work
	dir := filepath.Clean(req.Dir)
	start, err := project.Find(dir)
	inCheckout := err == nil
	if err != nil && !errors.Is(err, project.ErrNotACheckout) && !errors.Is(err, fs.ErrNotExist) {
		return w, err
	}
	w.start = start.Root
	for _, folder := range foldersOf(req.Command, dir) {
		if folder == dir {
			w.add(folder, start, inCheckout)
			continue
		}
		c, found, err := checkoutAround(folder)
		if err != nil {
			return w, err
		}
		if found {
			w.add(c.Root, c, true)
		}
	}
	if len(w.checkouts) == 0 && inCheckout {
		w.checkouts = append(w.checkouts, start)
	}
	return w, nil
}

func (w *work) add(folder string, c project.Checkout, isCheckout bool) {
	if isCheckout {
		folder = c.Root
	}
	if slices.Contains(w.folders, folder) {
		return
	}
	w.folders = append(w.folders, folder)
	if isCheckout {
		w.checkouts = append(w.checkouts, c)
	}
}

func checkoutAround(folder string) (project.Checkout, bool, error) {
	for {
		c, err := project.Find(folder)
		switch {
		case err == nil:
			return c, true, nil
		case errors.Is(err, project.ErrNotACheckout):
			return c, false, nil
		case !errors.Is(err, fs.ErrNotExist) || folder == filepath.Dir(folder):
			return c, false, err
		}
		folder = filepath.Dir(folder)
	}
}

func outsideCheckouts(folder string) bool {
	_, err := project.Find(folder)
	return errors.Is(err, project.ErrNotACheckout)
}
