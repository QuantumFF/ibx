package api

import "time"

type Device struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Paired time.Time `json:"paired"`
	Used   time.Time `json:"used"`
}

type Pair struct {
	Code string `json:"code"`
}

type RemoveDevice struct {
	ID string `json:"id"`
}
