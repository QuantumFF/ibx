package api

type Done struct {
	Notice string `json:"notice"`
}

type Move struct {
	Run      string `json:"run"`
	Position int    `json:"position"`
}

type Stop struct {
	Run string `json:"run"`
}
