package routing

import (
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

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
		if c, found := checkoutAround(folder); found {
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

func checkoutAround(folder string) (project.Checkout, bool) {
	c, err := project.Find(folder)
	for errors.Is(err, fs.ErrNotExist) && folder != filepath.Dir(folder) {
		folder = filepath.Dir(folder)
		c, err = project.Find(folder)
	}
	return c, err == nil
}

func outsideCheckouts(folder string) bool {
	_, err := project.Find(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return strings.ContainsAny(folder, "*?[{") && !matchesInOneCheckout(folder)
	}
	return err != nil
}

var alternatives = regexp.MustCompile(`\{[^{}]*\}`)

func matchesInOneCheckout(pattern string) bool {
	around, found := checkoutAround(pattern)
	matches, err := filepath.Glob(alternatives.ReplaceAllString(pattern, "*"))
	return found && err == nil && !slices.ContainsFunc(matches, func(match string) bool {
		c, found := checkoutAround(match)
		return found && c.Root != around.Root
	})
}
