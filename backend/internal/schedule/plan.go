package schedule

// Hesaplanan (keşif × norm) planın kayıt öncesi taslağı.

const (
	linkLogic    = "logic"
	linkResource = "resource"
)

type planLink struct {
	Pred    string // faaliyet kodu
	DepType string
	Lag     int
	Kind    string
}

type planActivity struct {
	Code, Name, Phase           string
	Quantity, Cost              *float64
	Unit                        string
	CrewSize, DurationDays      *int
	PlannedStart, PlannedFinish string
	PozID                       string // poza bağlıysa ilerleme hakedişten
	Attributes                  map[string]any
	Links                       []planLink
}

type schedulePlan struct {
	Source     string // audit kaydındaki kaynak
	Replace    bool   // mevcut program aynı işlemde silinip yerine yazılır
	Activities []planActivity
}
