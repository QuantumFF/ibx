package api

type Approvals struct {
	Passwords []PasswordStep `json:"passwords"`
	Requests  []Approval     `json:"requests"`
}

type PasswordStep struct {
	Machine string `json:"machine"`
	Intro   string `json:"intro"`
	Title   string `json:"title"`
	Command string `json:"command"`
}

type Approval struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	File    string   `json:"file"`
	Machine string   `json:"machine"`
	Detail  string   `json:"detail"`
	Choices []Choice `json:"choices"`
}

type Choice struct {
	Answer string `json:"answer"`
	Label  string `json:"label"`
}

type Approve struct {
	ID     string `json:"id"`
	Answer string `json:"answer"`
}

type SudoPassword struct {
	Machine  string `json:"machine"`
	Password string `json:"password"`
	Save     bool   `json:"save"`
}

type NoSudoPassword struct {
	Machine string `json:"machine"`
}
