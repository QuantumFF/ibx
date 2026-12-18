package settings_test

import (
	"errors"
	"testing"

	"github.com/QuantumFF/ibx/internal/settings"
)

func TestSettingsThatWaitedInACheckoutAreListedWithEveryProjects(t *testing.T) {
	first, second, state := newCheckout(t), newCheckout(t), t.TempDir()
	editByHand(t, first, "os = \"linux\"\n")
	editByHand(t, second, "os = \"linux\"\n")
	if err := settings.RequireTrusted(first, state); !errors.Is(err, settings.ErrWaitingForApproval) {
		t.Fatalf("first: %v", err)
	}
	if err := settings.RequireTrusted(second, state); !errors.Is(err, settings.ErrWaitingForApproval) {
		t.Fatalf("second: %v", err)
	}

	waiting, err := settings.EveryWaitingApproval(state)()
	if err != nil || len(waiting) != 2 {
		t.Fatalf("waiting %+v, %v; want both Projects' settings", waiting, err)
	}
	if waiting[0].ID == waiting[1].ID {
		t.Errorf("two Projects' settings wait under the same name %s", waiting[0].ID)
	}
	if err := waiting[0].Grant(); err != nil {
		t.Fatal(err)
	}
	if again, err := settings.EveryWaitingApproval(state)(); err != nil || len(again) != 1 || again[0].ID != waiting[1].ID {
		t.Errorf("after approving one, waiting %+v, %v", again, err)
	}
}

func TestACheckoutNeverSeenWaitingIsNotListed(t *testing.T) {
	c, state := newCheckout(t), t.TempDir()
	editByHand(t, c, "os = \"linux\"\n")
	if waiting, err := settings.EveryWaitingApproval(state)(); err != nil || len(waiting) != 0 {
		t.Errorf("waiting %+v, %v; want none before ibx looked at the Checkout", waiting, err)
	}
}
