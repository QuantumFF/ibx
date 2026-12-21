package dashboard_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
)

type statsJSON struct {
	Period struct {
		Name  string `json:"name"`
		Label string `json:"label"`
		Every string `json:"every"`
	} `json:"period"`
	Totals struct {
		Runs          int     `json:"runs"`
		Succeeded     int     `json:"succeeded"`
		SuccessRate   int     `json:"success_rate"`
		Failed        int     `json:"failed"`
		Change        int     `json:"change"`
		MedianMs      float64 `json:"median_ms"`
		SlowestMs     float64 `json:"slowest_ms"`
		OverheadShare int     `json:"overhead_share"`
		OverheadEach  float64 `json:"overhead_each_ms"`
	} `json:"totals"`
	Activity struct {
		Every   string `json:"every"`
		Busiest int    `json:"busiest"`
		Columns []struct {
			Succeeded int `json:"succeeded"`
			Failed    int `json:"failed"`
		} `json:"columns"`
	} `json:"activity"`
	ByMachine []shareJSON `json:"by_machine"`
	ByAgent   []shareJSON `json:"by_agent"`
	Commands  []shareJSON `json:"commands"`
	Phases    []struct {
		Name    string  `json:"name"`
		Tone    string  `json:"tone"`
		TookMs  float64 `json:"took_ms"`
		Percent int     `json:"percent"`
	} `json:"phases"`
	Recent   []loggedJSON `json:"recent"`
	Failures []loggedJSON `json:"failures"`
}

type shareJSON struct {
	Name     string  `json:"name"`
	Runs     int     `json:"runs"`
	Failed   int     `json:"failed"`
	Percent  int     `json:"percent"`
	MedianMs float64 `json:"median_ms"`
}

type loggedJSON struct {
	Run      string `json:"run"`
	Command  string `json:"command"`
	Outcome  string `json:"outcome"`
	ExitCode *int   `json:"exit_code"`
	Segments []struct {
		Name   string  `json:"name"`
		TookMs float64 `json:"took_ms"`
	} `json:"segments"`
}

func statsFor(t *testing.T, s session, path string) statsJSON {
	t.Helper()
	status, body := s.get(t, path)
	var stats statsJSON
	if err := json.Unmarshal([]byte(body), &stats); status != http.StatusOK || err != nil {
		t.Fatalf("%s answered %d %q: %v", path, status, body, err)
	}
	return stats
}

func TestTheStatisticsAPISummarisesTheRunLogForThePeriod(t *testing.T) {
	s := open(t, busyPool{}, defaults())
	stats := statsFor(t, s, "/api/stats?period=24h")
	if stats.Period.Name != "24h" || stats.Period.Label != "24 hours" || stats.Activity.Every != "hour" {
		t.Errorf("the period is %+v and the chart counts every %q, want 24 hours by the hour", stats.Period, stats.Activity.Every)
	}
	totals := stats.Totals
	if totals.Runs != 2 || totals.Succeeded != 1 || totals.Failed != 1 || totals.SuccessRate != 50 || totals.Change != 2 {
		t.Errorf("the totals are %+v, want 2 Runs, 1 succeeded, 1 failed, 50%%, 2 more than before", totals)
	}
	if totals.MedianMs != 3000 || totals.SlowestMs != 4000 || totals.OverheadShare != 13 || totals.OverheadEach != 500 {
		t.Errorf("the times are %+v, want a 3 s median, 4 s slowest, 13%% overhead of 500 ms a Run", totals)
	}
	ran := 0
	for _, c := range stats.Activity.Columns {
		ran += c.Succeeded + c.Failed
	}
	if ran != 2 || stats.Activity.Busiest != 2 || len(stats.Activity.Columns) < 24 {
		t.Errorf("the chart has %d columns holding %d Runs, at most %d in one, want every hour and both Runs in one", len(stats.Activity.Columns), ran, stats.Activity.Busiest)
	}
	if len(stats.ByMachine) != 1 || stats.ByMachine[0] != (shareJSON{Name: "desk", Runs: 2, Failed: 1, Percent: 100, MedianMs: 3000}) {
		t.Errorf("by Machine is %+v", stats.ByMachine)
	}
	if len(stats.ByAgent) != 2 || stats.ByAgent[0].Name != "A person" || stats.ByAgent[1].Name != "claude" {
		t.Errorf("by agent is %+v, want A person and claude", stats.ByAgent)
	}
	if len(stats.Commands) != 2 || stats.Commands[0].Name != "make lint" {
		t.Errorf("the commands are %+v", stats.Commands)
	}
	if len(stats.Phases) != 6 || stats.Phases[4].Name != "The command" || stats.Phases[4].TookMs != 3500 || stats.Phases[4].Percent != 88 {
		t.Errorf("the phases are %+v, want the command to take 3.5 s, 88%%", stats.Phases)
	}
	if len(stats.Recent) != 2 || stats.Recent[0].Run != "a2" || stats.Recent[0].Outcome != "failed" || stats.Recent[0].ExitCode == nil || *stats.Recent[0].ExitCode != 2 {
		t.Errorf("the recent Runs are %+v, want make lint first with exit code 2", stats.Recent)
	}
	if segments := stats.Recent[1].Segments; len(segments) != 4 || segments[0].Name != "Connecting" || segments[0].TookMs != 100 {
		t.Errorf("make test's time went %+v, want 4 steps beginning with 0.1 s connecting", segments)
	}
	if len(stats.Failures) != 1 || stats.Failures[0].Command != "make lint" {
		t.Errorf("the failures are %+v", stats.Failures)
	}
}

func TestTheStatisticsAPIChoosesThePeriodFromTheAddress(t *testing.T) {
	s := open(t, busyPool{}, defaults())
	for path, want := range map[string]string{"/api/stats?period=7d": "4 hours", "/api/stats?period=30d": "day", "/api/stats": "hour", "/api/stats?period=year": "hour"} {
		if every := statsFor(t, s, path).Activity.Every; every != want {
			t.Errorf("%s counts Runs every %q, want every %q", path, every, want)
		}
	}
}

type poolJSON struct {
	Machines []struct {
		Name    string `json:"name"`
		Reached bool   `json:"reached"`
		State   string `json:"state"`
		Load    string `json:"load"`
		Badge   struct {
			Label string `json:"label"`
			Tone  string `json:"tone"`
		} `json:"badge"`
		Report *struct {
			Cores         int     `json:"cores"`
			Load          float64 `json:"load"`
			LoadPercent   int     `json:"load_percent"`
			MemoryUsed    uint64  `json:"memory_used"`
			MemoryTotal   uint64  `json:"memory_total"`
			MemoryPercent int     `json:"memory_percent"`
			Going         int     `json:"going"`
			Slots         int     `json:"slots"`
			SlotsPercent  int     `json:"slots_percent"`
		} `json:"report"`
		Current []struct {
			Run     string `json:"run"`
			Command string `json:"command"`
			From    string `json:"from"`
			Reason  string `json:"reason"`
		} `json:"current"`
	} `json:"machines"`
	Queue          []map[string]any `json:"queue"`
	QueueError     string           `json:"queue_error"`
	Approvals      int              `json:"approvals"`
	ApprovalsError string           `json:"approvals_error"`
	Going          int              `json:"going"`
	Taking         int              `json:"taking"`
	FreeCores      int              `json:"free_cores"`
	AllCores       int              `json:"all_cores"`
	Waiting        int              `json:"waiting"`
	Oldest         *string          `json:"oldest"`
}

func TestThePoolAPIGivesEachMachinesStateAndWhatWaits(t *testing.T) {
	s := open(t, busyPool{}, defaults())
	status, body := s.get(t, "/api/pool")
	var p poolJSON
	if err := json.Unmarshal([]byte(body), &p); status != http.StatusOK || err != nil || len(p.Machines) != 1 {
		t.Fatalf("/api/pool answered %d %q: %v", status, body, err)
	}
	desk := p.Machines[0]
	if desk.Name != "desk" || desk.State != "desk can take Runs, with 7 of 8 cores and 14 GiB of memory free" || desk.Load != "load 1.0 on 8 cores, 14.0 GiB of 16.0 GiB memory free" {
		t.Errorf("desk is %+v", desk)
	}
	if desk.Badge.Label != "Taking Runs" || desk.Badge.Tone != "ok" {
		t.Errorf("desk's badge is %+v, want Taking Runs", desk.Badge)
	}
	if r := desk.Report; r == nil || r.Cores != 8 || r.LoadPercent != 13 || r.MemoryUsed != 2<<30 || r.MemoryPercent != 13 || r.Going != 1 || r.Slots != 8 || r.SlotsPercent != 13 {
		t.Errorf("desk's readings are %+v", r)
	}
	if len(desk.Current) != 1 || desk.Current[0].Run != "r1" || desk.Current[0].From != "laptop" || desk.Current[0].Reason != "desk had the most free room" {
		t.Errorf("desk's current Runs are %+v", desk.Current)
	}
	if p.Approvals != 1 || p.Queue == nil || len(p.Queue) != 0 || p.QueueError != "" || p.ApprovalsError != "" {
		t.Errorf("the Pool has %d approvals and the Queue %v (%q, %q), want 1 approval and an empty Queue", p.Approvals, p.Queue, p.QueueError, p.ApprovalsError)
	}
	if p.Going != 1 || p.Taking != 1 || p.FreeCores != 7 || p.AllCores != 8 || p.Waiting != 0 || p.Oldest != nil {
		t.Errorf("the Pool's figures are %+v", p)
	}
}

func TestThePoolAPISaysWhenTheQueueCannotBeRead(t *testing.T) {
	p := newWaitingPool()
	p.trouble = errors.New("tower didn't answer")
	s := open(t, p, defaults())
	_, body := s.get(t, "/api/pool")
	var got poolJSON
	if err := json.Unmarshal([]byte(body), &got); err != nil || got.QueueError != "tower didn't answer" || len(got.Queue) != 2 || got.Waiting != 2 || got.Oldest == nil {
		t.Errorf("/api/pool answered %q: %v, want the Runs that desk gave and the problem", body, err)
	}
}
