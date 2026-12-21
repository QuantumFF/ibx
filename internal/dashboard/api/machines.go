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
