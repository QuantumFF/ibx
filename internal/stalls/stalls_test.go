package stalls_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/stalls"
)

func write(t *testing.T, state, machine string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(state, "stalls"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "stalls", machine+".json"), content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAStallCountsForItsMachineUntilThePeriodEnds(t *testing.T) {
	cases := []struct {
		name string
		ago  time.Duration
		want bool
	}{
		{"just now", 0, true},
		{"shortly before the end", stalls.LeftOutFor - time.Minute, true},
		{"past the end", stalls.LeftOutFor + time.Second, false},
		{"in the future, after the clock went back", -time.Hour, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := t.TempDir()
			data, err := json.Marshal(stalls.Stall{At: time.Now().Add(-c.ago), Error: "went silent"})
			if err != nil {
				t.Fatal(err)
			}
			write(t, state, "desk", data)
			if _, got := stalls.Current(state, "desk"); got != c.want {
				t.Errorf("Current() = %v, want %v", got, c.want)
			}
			if _, got := stalls.Current(state, "laptop"); got {
				t.Error("a stall on desk also counts for laptop")
			}
		})
	}
}

func TestAnUnreadableRecordLeavesNoMachineOut(t *testing.T) {
	state := t.TempDir()
	write(t, state, "desk", []byte("{"))
	if s, found := stalls.Current(state, "desk"); found {
		t.Errorf("Current() = %+v from a broken record, want none", s)
	}
}

func TestConcurrentRunsRecordAndReadStalls(t *testing.T) {
	state := t.TempDir()
	if err := stalls.Remember(state, "desk", "went silent"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			for range 50 {
				if err := stalls.Remember(state, "desk", "went silent"); err != nil {
					t.Error(err)
				}
				if s, found := stalls.Current(state, "desk"); !found || s.Error != "went silent" {
					t.Errorf("Current() = %+v, %v while others record a stall", s, found)
				}
			}
		})
	}
	wg.Wait()
	left, err := os.ReadDir(filepath.Join(state, "stalls"))
	if err != nil || len(left) != 1 {
		t.Errorf("the folder holds %v, %v; want one record", left, err)
	}
}

func TestForgettingAMachineDeletesItsStall(t *testing.T) {
	state := t.TempDir()
	if err := stalls.Remember(state, "desk", "went silent"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := stalls.ForgetMachine(state, "desk"); err != nil {
			t.Fatal(err)
		}
	}
	if _, found := stalls.Current(state, "desk"); found {
		t.Error("the stall is still there")
	}
}
