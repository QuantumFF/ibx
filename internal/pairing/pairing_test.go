package pairing

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func newStore(t *testing.T) (Store, *clock) {
	t.Helper()
	c := &clock{at: time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)}
	return Store{state: filepath.Join(t.TempDir(), "state"), now: c.now}, c
}

func pair(t *testing.T, s Store, held, name string) string {
	t.Helper()
	code, err := s.NewCode()
	if err != nil {
		t.Fatal(err)
	}
	key, err := s.Trade(code, held, name)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func known(t *testing.T, s Store, key string) bool {
	t.Helper()
	_, known, _, err := s.Recognise(key)
	if err != nil {
		t.Fatal(err)
	}
	return known
}

func TestACodePairsOneDeviceWithinFiveMinutes(t *testing.T) {
	s, c := newStore(t)
	code, err := s.NewCode()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Trade("made-up", "", "phone"); !errors.Is(err, ErrCode) {
		t.Errorf("a made-up code gave %v", err)
	}
	c.at = c.at.Add(CodeLasts - time.Second)
	key, err := s.Trade(code, "", "phone")
	if err != nil || !known(t, s, key) {
		t.Fatalf("the code gave a key that isn't known: %v", err)
	}
	if _, err := s.Trade(code, "", "phone"); !errors.Is(err, ErrCode) {
		t.Errorf("a used code gave %v", err)
	}
	late, err := s.NewCode()
	if err != nil {
		t.Fatal(err)
	}
	c.at = c.at.Add(CodeLasts)
	if _, err := s.Trade(late, "", "phone"); !errors.Is(err, ErrCode) {
		t.Errorf("a code 5 minutes old gave %v", err)
	}
}

func TestADeviceLeftIdleFor30DaysHasToPairAgain(t *testing.T) {
	s, c := newStore(t)
	key := pair(t, s, "", "phone")
	for range 3 {
		c.at = c.at.Add(IdleLimit - time.Hour)
		if _, known, renewed, err := s.Recognise(key); err != nil || !known || !renewed {
			t.Fatalf("a device used within 30 days is known %v, renewed %v: %v", known, renewed, err)
		}
	}
	if _, _, renewed, _ := s.Recognise(key); renewed {
		t.Error("a device is renewed on every request")
	}
	c.at = c.at.Add(IdleLimit)
	if known(t, s, key) {
		t.Error("a device idle for 30 days is still known")
	}
}

func TestPairingAPairedBrowserAgainKeepsOneDevice(t *testing.T) {
	s, _ := newStore(t)
	first := pair(t, s, "", "Firefox")
	second := pair(t, s, first, "Firefox on Linux")
	devices, err := s.Devices()
	if err != nil || len(devices) != 1 || devices[0].Name != "Firefox on Linux" {
		t.Errorf("the devices are %+v: %v", devices, err)
	}
	if known(t, s, first) || !known(t, s, second) {
		t.Error("pairing again should replace the old key with the new one")
	}
}

func TestARemovedDeviceIsUnknown(t *testing.T) {
	s, _ := newStore(t)
	phone, desk := pair(t, s, "", "phone"), pair(t, s, "", "desk")
	devices, _ := s.Devices()
	if removed, err := s.Remove(devices[0].ID); err != nil || removed.Name != "phone" {
		t.Fatalf("removed %+v: %v", removed, err)
	}
	if known(t, s, phone) || !known(t, s, desk) {
		t.Error("removing the phone should leave only the desk")
	}
	if _, err := s.Remove(devices[0].ID); !errors.Is(err, ErrUnknown) {
		t.Errorf("removing it twice gave %v", err)
	}
	if known(t, s, "") {
		t.Error("an empty key is known")
	}
}

func TestTheRecordHoldsNoCodeOrKey(t *testing.T) {
	s, _ := newStore(t)
	key := pair(t, s, "", "phone")
	code, err := s.NewCode()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.state, recordFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), key) || strings.Contains(string(data), code) {
		t.Errorf("the record holds a secret:\n%s", data)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the record's mode is %v: %v", info.Mode(), err)
	}
}

func TestADeviceStaysKnownWhenItsLastUseCannotBeSaved(t *testing.T) {
	s, c := newStore(t)
	key := pair(t, s, "", "phone")
	c.at = c.at.Add(time.Hour)
	if err := os.Mkdir(filepath.Join(s.state, recordFile+".partial"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, known, renewed, err := s.Recognise(key); err != nil || !known || renewed {
		t.Errorf("known %v, renewed %v: %v", known, renewed, err)
	}
}
