package dashboard_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/QuantumFF/ibx/internal/update"
)

type updatingPool struct {
	pool
	asked []string
}

func (*updatingPool) Updates() (update.Status, error) {
	return update.Status{Running: "1.0.0", Installed: "1.0.1", Program: "/home/me/bin/ibx", Automatic: true, Checked: time.Unix(1700000000, 0).UTC(), Previous: "1.0.0"}, nil
}

func (p *updatingPool) InstallUpdate() (string, error) {
	p.asked = append(p.asked, "install")
	return "Updated ibx from 1.0.0 to 1.0.1.", nil
}

func (p *updatingPool) RollBackUpdate() (string, error) {
	p.asked = append(p.asked, "roll back")
	return "", errors.New("ibx keeps no earlier build to go back to")
}

func (p *updatingPool) SetAutomaticUpdates(on bool) (string, error) {
	if on {
		p.asked = append(p.asked, "on")
		return "Automatic updates are on.", nil
	}
	p.asked = append(p.asked, "off")
	return "Automatic updates are off.", nil
}

func TestTheUpdatesAPISaysWhatIsInstalled(t *testing.T) {
	s := open(t, &updatingPool{}, defaults())
	status, body := s.get(t, "/api/updates")
	var got map[string]any
	if err := json.Unmarshal([]byte(body), &got); status != http.StatusOK || err != nil {
		t.Fatalf("/api/updates answered %d %q: %v", status, body, err)
	}
	for key, want := range map[string]any{"running": "1.0.0", "installed": "1.0.1", "program": "/home/me/bin/ibx", "automatic": true, "checked": "2023-11-14T22:13:20Z", "previous": "1.0.0", "problem": "", "refusal": "", "skipping": false} {
		if got[key] != want {
			t.Errorf("%s is %v, want %v", key, got[key], want)
		}
	}
	if _, ok := got["updated"]; ok {
		t.Errorf("an ibx that never updated has the time %v", got["updated"])
	}
}

func TestTheUpdatesPagesActionsReachTheUpdater(t *testing.T) {
	p := &updatingPool{}
	s := open(t, p, defaults())
	for _, test := range []struct {
		path   string
		body   any
		status int
		answer string
	}{
		{"/api/updates/install", map[string]any{}, http.StatusOK, `{"notice":"Updated ibx from 1.0.0 to 1.0.1."}`},
		{"/api/updates/rollback", map[string]any{}, http.StatusConflict, "ibx keeps no earlier build to go back to"},
		{"/api/updates/automatic", map[string]any{"on": true}, http.StatusOK, `{"notice":"Automatic updates are on."}`},
		{"/api/updates/automatic", map[string]any{"on": false}, http.StatusOK, `{"notice":"Automatic updates are off."}`},
	} {
		if status, body := s.act(t, test.path, test.body); status != test.status || strings.TrimSpace(body) != test.answer {
			t.Errorf("%s with %v answered %d %q, want %d %q", test.path, test.body, status, body, test.status, test.answer)
		}
	}
	if want := []string{"install", "roll back", "on", "off"}; !slices.Equal(p.asked, want) {
		t.Errorf("the updater was asked to %q, want %q", p.asked, want)
	}
}
