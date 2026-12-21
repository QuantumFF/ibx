package api

import "time"

type Phase struct {
	Name   string  `json:"name"`
	Tone   string  `json:"tone"`
	Millis float64 `json:"millis"`
}

type LoggedRun struct {
	Run      string    `json:"run"`
	Kind     string    `json:"kind"`
	Command  string    `json:"command"`
	Machine  string    `json:"machine"`
	Checkout string    `json:"checkout"`
	Project  string    `json:"project"`
	Agent    string    `json:"agent"`
	Sender   string    `json:"sender"`
	Reason   string    `json:"reason"`
	Error    string    `json:"error"`
	Start    time.Time `json:"start"`
	Millis   float64   `json:"millis"`
	Exit     *int      `json:"exit,omitempty"`
	Outcome  string    `json:"outcome"`
	Memory   uint64    `json:"memory"`
	Rejoined bool      `json:"rejoined"`
	Lost     bool      `json:"lost"`
	Moved    bool      `json:"moved"`
	Repeats  string    `json:"repeats"`
	Phases   []Phase   `json:"phases"`
}

type Runs struct {
	Found     []LoggedRun `json:"found"`
	Problem   string      `json:"problem"`
	Machines  []string    `json:"machines"`
	Checkouts []string    `json:"checkouts"`
}

type Chunk struct {
	Stderr bool   `json:"stderr"`
	Text   string `json:"text"`
}

type Output struct {
	Machine  string  `json:"machine"`
	Command  string  `json:"command"`
	Finished bool    `json:"finished"`
	Exit     *int    `json:"exit,omitempty"`
	Ending   string  `json:"ending"`
	Skipped  int64   `json:"skipped"`
	Chunks   []Chunk `json:"chunks"`
}

type Run struct {
	ID     string     `json:"id"`
	Output *Output    `json:"output,omitempty"`
	Unread string     `json:"unread"`
	Logged *LoggedRun `json:"logged,omitempty"`
}
