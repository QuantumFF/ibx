package helper

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	RenewReservationEvery = 10 * time.Second
	ReservationsFolder    = "reservations"
)

var reservationLasts = 30 * time.Second

type Reservation struct {
	Refused string `json:"refused,omitempty"`
	Report  Report `json:"report"`
}

func reservationsDir(state string) string {
	return filepath.Join(state, ReservationsFolder)
}

func reservationOf(state, run string) (string, error) {
	if !runID.MatchString(run) {
		return "", fmt.Errorf("%q is not a Run identifier", run)
	}
	return filepath.Join(reservationsDir(state), run), nil
}

func reserveRoom(state, run string, seen int, short bool) (Reservation, error) {
	path, err := reservationOf(state, run)
	if err != nil {
		return Reservation{}, err
	}
	if err := os.MkdirAll(reservationsDir(state), 0o700); err != nil {
		return Reservation{}, err
	}
	unlock, err := lockFile(filepath.Join(state, StartLockFile))
	if err != nil {
		return Reservation{}, err
	}
	defer unlock()
	refused, err := reservationRefusal(state, run, seen, short)
	if err != nil {
		return Reservation{}, err
	}
	if refused == "" {
		if err := leaveQueue(state, run); err != nil {
			return Reservation{}, err
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			return Reservation{}, err
		}
		now := time.Now()
		if err := os.Chtimes(path, now, now); err != nil {
			return Reservation{}, err
		}
	}
	r, err := report(state, nil)
	return Reservation{Refused: refused, Report: r}, err
}

func reservationRefusal(state, run string, seen int, short bool) (string, error) {
	if live, err := reservedFor(state, run); err != nil || live {
		return "", err
	}
	ahead, err := aheadOf(state, run, short)
	if err != nil {
		return "", err
	}
	if refused, err := newRunRefusal(state, run, ahead); err != nil || refused != "" {
		return refused, err
	}
	going, err := goingExcept(state, run)
	if err != nil {
		return "", err
	}
	if going+ahead > seen {
		return fmt.Sprintf("this Machine took on more since ibx asked, and has %s going", runCount(going)), nil
	}
	return "", nil
}

func reservedFor(state, run string) (bool, error) {
	path, err := reservationOf(state, run)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return time.Since(info.ModTime()) < reservationLasts, nil
}

func releaseRoom(state, run string) error {
	path, err := reservationOf(state, run)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func reservations(state string, except ...string) (int, error) {
	entries, err := os.ReadDir(reservationsDir(state))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	count := 0
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		if time.Since(info.ModTime()) >= reservationLasts {
			_ = os.Remove(filepath.Join(reservationsDir(state), e.Name()))
			continue
		}
		if !slices.Contains(except, e.Name()) {
			count++
		}
	}
	return count, nil
}

func goingExcept(state, except string) (int, error) {
	runs, err := listRuns(state)
	if err != nil {
		return 0, err
	}
	reserved, err := reservations(state, append(settingUp(runs), except)...)
	return unfinished(runs) + reserved, err
}

func settingUp(runs []RunInfo) []string {
	var parents []string
	for _, r := range runs {
		if !r.Finished && r.SetupFor != "" {
			parents = append(parents, r.SetupFor)
		}
	}
	return parents
}

func aheadOf(state, run string, short bool) (int, error) {
	if short {
		return 0, nil
	}
	waiting, err := queue(state)
	return Report{Queue: waiting}.Ahead(run), err
}
