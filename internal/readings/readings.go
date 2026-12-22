package readings

import (
	"time"
)

type Source interface {
	Now() time.Time
	Disk(path string) (Disk, error)
	Memory() (Memory, error)
	CPU() (CPU, error)
	Load() (Load, error)
	Power() (Power, error)
	Programs() ([]Program, error)
	Detail(pid int, variables ...string) Detail
}

type Disk struct {
	Total uint64 `json:"total"`
	Free  uint64 `json:"free"`
}

func (d Disk) FreeShare() float64 {
	if d.Total == 0 {
		return 1
	}
	return float64(d.Free) / float64(d.Total)
}

type Memory struct {
	Total     uint64 `json:"total"`
	Available uint64 `json:"available"`
}

type CPU struct {
	Cores int           `json:"cores"`
	Busy  time.Duration `json:"busy"`
	Total time.Duration `json:"total"`
}

type Load struct {
	Average float64 `json:"average"`
}

type Power struct {
	Battery bool `json:"battery"`
	Plugged bool `json:"plugged"`
}

type Program struct {
	PID  int           `json:"pid"`
	PPID int           `json:"ppid"`
	Name string        `json:"name"`
	CPU  time.Duration `json:"cpu"`

	Reaped  time.Duration `json:"reaped"`
	Memory  uint64        `json:"memory"`
	Started time.Time     `json:"started,omitzero"`
}

type Detail struct {
	Args []string          `json:"args"`
	Dir  string            `json:"dir"`
	Env  map[string]string `json:"env"`
}
