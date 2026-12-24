package main_test

import (
	"strings"
	"testing"
	"time"
)

func TestACopyEndsOnBothSidesWhenTheMachineHearsNothingFromTheSender(t *testing.T) {
	t.Parallel()
	p := newLostPool(t, 1, map[string]string{"a.txt": "a\n"})
	m := p.machines[0]
	p.sender.SilenceCopies(t)

	done := p.startRun(t, "true")
	waitUntil(t, "the copy to hold its Mirror on "+m.Name, 30*time.Second, func() bool {
		select {
		case e := <-done:
			t.Fatalf("ibx run ended before its copy began, with exit %d and stderr %q", e.exit, e.stderr)
		default:
		}
		return m.Exec(t, "pgrep -f 'helper [h]old' || true") != ""
	})

	select {
	case e := <-done:
		if e.exit == 0 || !hasIBXPrefix(e.stderr) {
			t.Errorf("ibx run exited %d with stderr %q, want a failure with an ibx message", e.exit, e.stderr)
		}
		if entries := readLog(t, p.sender, p.ibx); strings.Contains(entries[0].Error, "second copy") {
			t.Errorf("ibx copied to %s again after a silent copy: %s", m.Name, entries[0].Error)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("ibx run still waited 60 seconds after its copy to the Machine went silent")
	}
	if left := m.Exec(t, "pgrep -f -a 'helper [h]old' || true"); left != "" {
		t.Errorf("the copy still holds its Mirror on %s after ibx run gave up:\n%s", m.Name, left)
	}
}
