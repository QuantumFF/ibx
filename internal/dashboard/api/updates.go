package api

import "time"

type Updates struct {
	Running   string    `json:"running"`
	Installed string    `json:"installed"`
	Program   string    `json:"program"`
	Refusal   string    `json:"refusal"`
	Automatic bool      `json:"automatic"`
	Checked   time.Time `json:"checked,omitzero"`
	Updated   time.Time `json:"updated,omitzero"`
	Problem   string    `json:"problem"`
	Previous  string    `json:"previous"`
	Skipping  bool      `json:"skipping"`
	Unsigned  bool      `json:"unsigned"`
}

type SetAutomaticUpdates struct {
	On bool `json:"on"`
}
