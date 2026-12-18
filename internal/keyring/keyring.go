package keyring

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	gokeyring "github.com/zalando/go-keyring"
)

const wait = 30 * time.Second

var ErrUnavailable = errors.New("the keyring can't be used")

type Keyring struct {
	service string
}

func Open(service string) Keyring {
	return Keyring{service: service}
}

func (k Keyring) Get(name string) (secret string, found bool, err error) {
	err = k.call(func() error {
		var err error
		secret, err = gokeyring.Get(k.service, name)
		return err
	})
	if errors.Is(err, gokeyring.ErrNotFound) {
		return "", false, nil
	}
	return secret, err == nil, err
}

func (k Keyring) Set(name, secret string) error {
	return k.call(func() error { return gokeyring.Set(k.service, name, secret) })
}

func (k Keyring) Delete(name string) (found bool, err error) {
	err = k.call(func() error { return gokeyring.Delete(k.service, name) })
	if errors.Is(err, gokeyring.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (k Keyring) call(f func() error) error {
	if !busKnown() {
		return fmt.Errorf("%w: there is no session bus to reach one through", ErrUnavailable)
	}
	done := make(chan error, 1)
	go func() { done <- f() }()
	select {
	case err := <-done:
		if err == nil || errors.Is(err, gokeyring.ErrNotFound) {
			return err
		}
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	case <-time.After(wait):
		return fmt.Errorf("%w: it stayed locked for %s", ErrUnavailable, wait)
	}
}

func busKnown() bool {
	if address := os.Getenv("DBUS_SESSION_BUS_ADDRESS"); address != "" && address != "autolaunch:" {
		return true
	}
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		runtime = filepath.Join("/run/user", strconv.Itoa(os.Getuid()))
	}
	info, err := os.Stat(filepath.Join(runtime, "bus"))
	return err == nil && info.Mode()&os.ModeSocket != 0
}
