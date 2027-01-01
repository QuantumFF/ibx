package api

import "time"

type Runs struct {
	Found     []LoggedRun `json:"found"`
	Matched   Matched     `json:"matched"`
	Plot      Plot        `json:"plot"`
	Problem   string      `json:"problem"`
	Machines  []string    `json:"machines"`
	Checkouts []string    `json:"checkouts"`
}

type Matched struct {
	Entries  int     `json:"entries"`
	Runs     int     `json:"runs"`
	KeptHere int     `json:"kept_here"`
	Failed   int     `json:"failed"`
	MedianMs float64 `json:"median_ms"`
	SpentMs  float64 `json:"spent_ms"`
}

type Plot struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	Dots []Dot     `json:"dots"`
}

type Dot struct {
	Run     string    `json:"run"`
	Title   string    `json:"title"`
	Start   time.Time `json:"start"`
	TookMs  float64   `json:"took_ms"`
	Outcome string    `json:"outcome"`
}

type Chunk struct {
	Stderr bool   `json:"stderr"`
	Text   string `json:"text"`
}

type Output struct {
	Machine  string    `json:"machine"`
	Command  string    `json:"command"`
	Title    string    `json:"title"`
	Checkout string    `json:"checkout"`
	From     string    `json:"from"`
	Reason   string    `json:"reason"`
	Started  time.Time `json:"started,omitzero"`
	Finished bool      `json:"finished"`
	Exit     *int      `json:"exit,omitempty"`
	Ending   string    `json:"ending"`
	Skipped  int64     `json:"skipped"`
	Chunks   []Chunk   `json:"chunks"`
}

type PastRun struct {
	Run     string    `json:"run"`
	Start   time.Time `json:"start"`
	TookMs  float64   `json:"took_ms"`
	Machine string    `json:"machine"`
	Outcome string    `json:"outcome"`
}

type Run struct {
	ID      string     `json:"id"`
	Output  *Output    `json:"output,omitempty"`
	Unread  string     `json:"unread"`
	Logged  *LoggedRun `json:"logged,omitempty"`
	History []PastRun  `json:"history"`
}
