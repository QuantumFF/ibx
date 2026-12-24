package api

type MachineSettings struct {
	Name         string    `json:"name"`
	Sender       bool      `json:"sender"`
	Unchangeable string    `json:"unchangeable"`
	Paused       bool      `json:"paused"`
	Settings     []Setting `json:"settings"`
}

type Setting struct {
	Name    string   `json:"name"`
	Value   string   `json:"value"`
	Choices []string `json:"choices"`
	Hint    string   `json:"hint"`
}

type ChangeSettings struct {
	Machine  string         `json:"machine"`
	Settings []SettingField `json:"settings"`
}

type SettingField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Was   string `json:"was"`
}

type Pause struct {
	Machine string `json:"machine"`
	Paused  bool   `json:"paused"`
}

type Suggestions struct {
	Machines []Suggestion `json:"machines"`
	Notes    []string     `json:"notes"`
	Problem  string       `json:"problem"`
}

type Suggestion struct {
	Name    string   `json:"name"`
	From    []string `json:"from"`
	Offline bool     `json:"offline"`
}

type NamedMachine struct {
	Machine string `json:"machine"`
}

type MachineCheck struct {
	Machine    string   `json:"machine"`
	System     string   `json:"system"`
	Tools      []Tool   `json:"tools"`
	DiskFree   uint64   `json:"disk_free"`
	DiskTotal  uint64   `json:"disk_total"`
	MemoryFree uint64   `json:"memory_free"`
	MemoryAll  uint64   `json:"memory_all"`
	Install    *Install `json:"install"`
	Problem    string   `json:"problem"`
	Approvable bool     `json:"approvable"`
}

type Tool struct {
	Name  string `json:"name"`
	Found bool   `json:"found"`
}

type Install struct {
	Helper  string `json:"helper"`
	Size    int64  `json:"size"`
	Present bool   `json:"present"`
	Mirrors string `json:"mirrors"`
	Records string `json:"records"`
}

type RemoveMachine struct {
	Machine string `json:"machine"`
	Forget  bool   `json:"forget"`
}
