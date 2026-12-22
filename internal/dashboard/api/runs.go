package api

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
