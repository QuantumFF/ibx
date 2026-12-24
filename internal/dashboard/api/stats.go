package api

import "time"

type Period struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Every string `json:"every"`
}

type Stats struct {
	Period    Period      `json:"period"`
	Periods   []Period    `json:"periods"`
	Totals    Totals      `json:"totals"`
	Activity  Activity    `json:"activity"`
	ByMachine []Share     `json:"by_machine"`
	ByProject []Share     `json:"by_project"`
	ByAgent   []Share     `json:"by_agent"`
	Commands  []Share     `json:"commands"`
	Kept      []Share     `json:"kept"`
	Durations []Band      `json:"durations"`
	Phases    []Phase     `json:"phases"`
	Recent    []LoggedRun `json:"recent"`
	Failures  []LoggedRun `json:"failures"`
}

type Totals struct {
	Runs           int     `json:"runs"`
	Change         int     `json:"change"`
	Succeeded      int     `json:"succeeded"`
	SuccessRate    int     `json:"success_rate"`
	Failed         int     `json:"failed"`
	Broke          int     `json:"broke"`
	Lost           int     `json:"lost"`
	KeptHere       int     `json:"kept_here"`
	MedianMs       float64 `json:"median_ms"`
	P95Ms          float64 `json:"p95_ms"`
	SlowestMs      float64 `json:"slowest_ms"`
	SpentMs        float64 `json:"spent_ms"`
	Timed          int     `json:"timed"`
	OverheadShare  int     `json:"overhead_share"`
	OverheadEachMs float64 `json:"overhead_each_ms"`
	WaitedMs       float64 `json:"waited_ms"`
}

type Activity struct {
	Every   string    `json:"every"`
	Since   time.Time `json:"since"`
	Busiest int       `json:"busiest"`
	Columns []Column  `json:"columns"`
}

type Column struct {
	Start     time.Time          `json:"start"`
	Succeeded int                `json:"succeeded"`
	Failed    int                `json:"failed"`
	KeptHere  int                `json:"kept_here"`
	MedianMs  float64            `json:"median_ms"`
	P95Ms     float64            `json:"p95_ms"`
	BusyMs    map[string]float64 `json:"busy_ms"`
}

type Band struct {
	Label     string `json:"label"`
	Succeeded int    `json:"succeeded"`
	Failed    int    `json:"failed"`
}

type Share struct {
	Name          string    `json:"name"`
	Runs          int       `json:"runs"`
	Failed        int       `json:"failed"`
	FailedPercent int       `json:"failed_percent"`
	Percent       int       `json:"percent"`
	MedianMs      float64   `json:"median_ms"`
	SpentMs       float64   `json:"spent_ms"`
	Last          time.Time `json:"last"`
}

type Phase struct {
	Name    string  `json:"name"`
	Tone    string  `json:"tone"`
	TookMs  float64 `json:"took_ms"`
	Percent int     `json:"percent"`
}

type Segment struct {
	Name   string  `json:"name"`
	Tone   string  `json:"tone"`
	TookMs float64 `json:"took_ms"`
	At     float64 `json:"at"`
	Width  float64 `json:"width"`
}

type LoggedRun struct {
	Run        string    `json:"run"`
	Kind       string    `json:"kind"`
	Start      time.Time `json:"start"`
	TookMs     float64   `json:"took_ms"`
	Command    string    `json:"command"`
	Title      string    `json:"title"`
	Checkout   string    `json:"checkout"`
	Project    string    `json:"project"`
	Agent      string    `json:"agent"`
	Session    string    `json:"session"`
	Sender     string    `json:"sender"`
	Machine    string    `json:"machine"`
	Reason     string    `json:"reason"`
	Error      string    `json:"error"`
	ExitCode   *int      `json:"exit_code,omitempty"`
	Outcome    string    `json:"outcome"`
	PeakMemory uint64    `json:"peak_memory"`
	Rejoined   bool      `json:"rejoined"`
	Lost       bool      `json:"lost"`
	Moved      bool      `json:"moved"`
	Repeats    string    `json:"repeats"`
	Segments   []Segment `json:"segments"`
}
