package api

import "time"

type Project struct {
	ID             string          `json:"id"`
	Checkouts      []Checkout      `json:"checkouts"`
	Secrets        []ProjectSecret `json:"secrets"`
	SecretsProblem string          `json:"secrets_problem,omitempty"`
	Machines       []Permission    `json:"machines"`
}

type Checkout struct {
	Root     string   `json:"root"`
	Settings string   `json:"settings"`
	Exists   bool     `json:"exists"`
	Trust    string   `json:"trust"`
	Standing string   `json:"standing"`
	Problem  string   `json:"problem,omitempty"`
	Withheld []string `json:"withheld"`
}

type ProjectSecret struct {
	Name     string   `json:"name"`
	Commands []string `json:"commands"`
	Saved    bool     `json:"saved"`
}

type Permission struct {
	Machine string    `json:"machine"`
	Allowed bool      `json:"allowed"`
	Given   time.Time `json:"given,omitzero"`
}

type SaveSettings struct {
	Checkout string `json:"checkout"`
	Settings string `json:"settings"`
}

type SetSecret struct {
	Project string `json:"project"`
	Name    string `json:"name"`
	Value   string `json:"value"`
}

type DeleteSecret struct {
	Project string `json:"project"`
	Name    string `json:"name"`
}

type ChangePermission struct {
	Project string `json:"project"`
	Machine string `json:"machine"`
}
