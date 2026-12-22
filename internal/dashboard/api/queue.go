package api

import "time"

type Queued struct {
	Machine  string    `json:"machine"`
	Position int       `json:"position"`
	Reason   string    `json:"reason"`
	Run      string    `json:"run"`
	Command  string    `json:"command"`
	Checkout string    `json:"checkout"`
	From     string    `json:"from"`
	Since    time.Time `json:"since"`
	Order    int64     `json:"order"`
}
