package strategy

import "github.com/chinmay28/HHF/internal/day"

// Decision is the two paper accounts' values at a close. The paper package
// produces them; the performance comparison draws the models from them.
type Decision struct {
	Date day.Day `json:"date"`
	// MonthEnd marks a month's final close, the only kind the monthly
	// choice is made at.
	MonthEnd bool `json:"monthEnd"`
	// CPIGuided and WeeklyRatio are the paper accounts' values. Only their
	// ratios matter, so any common scale will do.
	CPIGuided   float64 `json:"cpiGuided"`
	WeeklyRatio float64 `json:"weeklyRatio"`
	// Selected is the model chosen at this close for the next session's
	// open. Empty except at a month-end.
	Selected Model `json:"selected,omitempty"`
}

// Active is the allocation the investor should be following on a date.
type Active struct {
	// Model is the selection in force.
	Model Model `json:"model,omitempty"`
	// Since is the month-end close the selection was last changed at, or
	// zero if it has not changed since the record began.
	Since day.Day `json:"since,omitempty"`
	// Target is that model's adopted target, and TargetAsOf the close it
	// was adopted at (zero if it predates the record).
	Target     Weights `json:"target"`
	TargetAsOf day.Day `json:"targetAsOf,omitempty"`
}
