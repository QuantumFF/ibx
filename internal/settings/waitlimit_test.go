package settings_test

import (
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/settings"
)

func TestTheWaitLimitIsTwoMinutesUnlessTheProjectSetsOne(t *testing.T) {
	if got := (settings.Settings{}).Wait(); got != 2*time.Minute {
		t.Errorf("the default wait limit is %s, want 2m0s", got)
	}
	s, err := settings.Parse([]byte(`wait_limit = "30s"`))
	if err != nil || s.Wait() != 30*time.Second {
		t.Errorf("wait_limit = \"30s\" gave %s and %v, want 30s", s.Wait(), err)
	}
	for _, bad := range []string{`wait_limit = "soon"`, `wait_limit = "-1m"`, `wait_limit = "0s"`} {
		if _, err := settings.Parse([]byte(bad)); err == nil || !strings.Contains(err.Error(), "wait_limit") {
			t.Errorf("%s gave the error %v, want one naming wait_limit", bad, err)
		}
	}
}
