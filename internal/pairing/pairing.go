package pairing

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

const (
	CodeLasts = 5 * time.Minute
	IdleLimit = 30 * 24 * time.Hour

	renewAfter = 5 * time.Minute
	recordFile = "devices.json"
	codeBytes  = 16
	keyBytes   = 32
	idBytes    = 6
)

var (
	ErrCode    = errors.New("this pairing link was used already or is older than 5 minutes. Run `ibx pair` in a terminal for a new one")
	ErrUnknown = errors.New("that device is no longer paired")
)

type Device struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Paired time.Time `json:"paired"`
	Used   time.Time `json:"used"`
	Key    string    `json:"key"`
}

type code struct {
	Sum  string    `json:"sum"`
	Ends time.Time `json:"ends"`
}

type record struct {
	Codes   []code   `json:"codes"`
	Devices []Device `json:"devices"`
}

type Store struct {
	state string
	now   func() time.Time
}

func NewStore(state string) Store {
	return Store{state: state, now: time.Now}
}

func (s Store) NewCode() (string, error) {
	c := random(codeBytes)
	return c, s.change(func(r *record) error {
		r.Codes = append(r.Codes, code{Sum: sum(c), Ends: s.now().Add(CodeLasts)})
		return nil
	})
}

func (s Store) Trade(given, held, name string) (string, error) {
	key := random(keyBytes)
	return key, s.change(func(r *record) error {
		i := slices.IndexFunc(r.Codes, func(c code) bool { return c.Sum == sum(given) })
		if i < 0 {
			return ErrCode
		}
		r.Codes = slices.Delete(r.Codes, i, i+1)
		now := s.now()
		if i := r.device(held); i >= 0 {
			r.Devices[i].Key, r.Devices[i].Name, r.Devices[i].Used = sum(key), name, now
			return nil
		}
		r.Devices = append(r.Devices, Device{ID: random(idBytes), Name: name, Paired: now, Used: now, Key: sum(key)})
		return nil
	})
}

func (s Store) Recognise(key string) (device Device, known, renewed bool, err error) {
	r, err := s.load()
	if err != nil {
		return Device{}, false, false, err
	}
	i := r.device(key)
	if i < 0 {
		return Device{}, false, false, nil
	}
	if s.now().Sub(r.Devices[i].Used) < renewAfter {
		return r.Devices[i], true, false, nil
	}
	err = s.change(func(r *record) error {
		if i := r.device(key); i >= 0 {
			r.Devices[i].Used = s.now()
			device, known = r.Devices[i], true
		}
		return nil
	})
	if err != nil {
		return r.Devices[i], true, false, nil
	}
	return device, known, known, nil
}

func (s Store) Devices() ([]Device, error) {
	r, err := s.load()
	return r.Devices, err
}

func (s Store) Remove(id string) (Device, error) {
	var removed Device
	err := s.change(func(r *record) error {
		i := slices.IndexFunc(r.Devices, func(d Device) bool { return d.ID == id })
		if i < 0 {
			return ErrUnknown
		}
		removed = r.Devices[i]
		r.Devices = slices.Delete(r.Devices, i, i+1)
		return nil
	})
	return removed, err
}

func (r record) device(key string) int {
	if key == "" {
		return -1
	}
	wanted := sum(key)
	return slices.IndexFunc(r.Devices, func(d Device) bool { return d.Key == wanted })
}

func (s Store) load() (record, error) {
	path := filepath.Join(s.state, recordFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return record{}, nil
	}
	if err != nil {
		return record{}, err
	}
	var r record
	if err := json.Unmarshal(data, &r); err != nil {
		return record{}, fmt.Errorf("reading %s: %w", path, err)
	}
	now := s.now()
	r.Codes = slices.DeleteFunc(r.Codes, func(c code) bool { return !now.Before(c.Ends) })
	r.Devices = slices.DeleteFunc(r.Devices, func(d Device) bool { return now.Sub(d.Used) >= IdleLimit })
	return r, nil
}

func (s Store) change(edit func(*record) error) error {
	if err := os.MkdirAll(s.state, 0o700); err != nil {
		return err
	}
	path := filepath.Join(s.state, recordFile)
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	r, err := s.load()
	if err != nil {
		return err
	}
	if err := edit(&r); err != nil {
		return err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	partial := path + ".partial"
	if err := os.WriteFile(partial, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(partial, path)
}

func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func sum(secret string) string {
	s := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(s[:])
}
