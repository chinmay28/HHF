package strategy

import "github.com/chinmay28/HHF/internal/day"

// Active is the allocation the investor should be following on a date.
type Active struct {
	// Model is the selection in force.
	Model Model `json:"model,omitempty"`
	// Since is the month-end close the selection was last changed at, or
	// zero if it has not changed since the record began.
	Since day.Day `json:"since,omitempty"`
	// Winner is the fund holding the momentum sleeve, as traded, or empty
	// before the sleeve began.
	Winner string `json:"winner,omitempty"`
	// Target is what the investment portfolio should hold: that model's
	// adopted target with 70% of its stocks in QQQM, 5% in VTI and 25% in
	// the winner.
	// ModelTarget is the model's own, with the stock funds equal, which
	// its paper account holds. TargetAsOf is the close the target was
	// adopted at (zero if it predates the record).
	Target      Ticket  `json:"target"`
	ModelTarget Weights `json:"modelTarget"`
	TargetAsOf  day.Day `json:"targetAsOf,omitempty"`
}
