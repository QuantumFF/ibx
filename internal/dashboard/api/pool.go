package api

import "time"

type Pool struct {
	Machines       []Machine  `json:"machines"`
	Queue          []Queued   `json:"queue"`
	QueueError     string     `json:"queue_error"`
	Approvals      int        `json:"approvals"`
	ApprovalsError string     `json:"approvals_error"`
	Going          int        `json:"going"`
	Busy           int        `json:"busy"`
	Reached        int        `json:"reached"`
	Taking         int        `json:"taking"`
	Paused         int        `json:"paused"`
	FreeCores      int        `json:"free_cores"`
	AllCores       int        `json:"all_cores"`
	Waiting        int        `json:"waiting"`
	Oldest         *time.Time `json:"oldest,omitempty"`
}

type Machine struct {
	Name    string       `json:"name"`
	Sender  bool         `json:"sender"`
	Reached bool         `json:"reached"`
	State   string       `json:"state"`
	Load    string       `json:"load"`
	Badge   Badge        `json:"badge"`
	Report  *Readings    `json:"report,omitempty"`
	Current []CurrentRun `json:"current"`

	Local []LocalCommand `json:"local"`
}

type LocalCommand struct {
	PID         int       `json:"pid"`
	Title       string    `json:"title"`
	Session     string    `json:"session"`
	SessionName string    `json:"session_name"`
	Reason      string    `json:"reason"`
	Dir         string    `json:"dir"`
	Started     time.Time `json:"started,omitzero"`
	Cores       float64   `json:"cores"`
	Memory      uint64    `json:"memory"`
}

type Badge struct {
	Label string `json:"label"`
	Tone  string `json:"tone"`
}

type Readings struct {
	OS            string   `json:"os"`
	Arch          string   `json:"arch"`
	Cores         int      `json:"cores"`
	Load          float64  `json:"load"`
	LoadPercent   int      `json:"load_percent"`
	MemoryUsed    uint64   `json:"memory_used"`
	MemoryTotal   uint64   `json:"memory_total"`
	MemoryPercent int      `json:"memory_percent"`
	Going         int      `json:"going"`
	Slots         int      `json:"slots"`
	RunLimit      int      `json:"run_limit"`
	SlotsPercent  int      `json:"slots_percent"`
	Battery       bool     `json:"battery"`
	Plugged       bool     `json:"plugged"`
	InUse         bool     `json:"in_use"`
	Paused        bool     `json:"paused"`
	Rules         []string `json:"rules"`
	Running       []string `json:"running"`
	DiskUsed      uint64   `json:"disk_used"`
	DiskFree      uint64   `json:"disk_free"`
	DiskTotal     uint64   `json:"disk_total"`
	DiskPercent   int      `json:"disk_percent"`
	Mirrors       []Mirror `json:"mirrors"`
}

type Mirror struct {
	Checkout string    `json:"checkout"`
	LastUsed time.Time `json:"last_used"`
}

type CurrentRun struct {
	Run      string    `json:"run"`
	Command  string    `json:"command"`
	Title    string    `json:"title"`
	From     string    `json:"from"`
	Reason   string    `json:"reason"`
	SetupFor string    `json:"setup_for"`
	Checkout string    `json:"checkout"`
	Started  time.Time `json:"started,omitzero"`
}
