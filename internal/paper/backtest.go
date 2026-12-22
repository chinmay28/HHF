package paper

import (
	_ "embed"
	"encoding/json"
	"sync"
)

// Backtest is the guide's historical simulation, as the tracker charts it:
// what $10,000 at the December 31, 2004 close became, month by month,
// under the strategy, each model alone, and the alternatives the manual
// weighs it against (section 12). All of it is simulated, after modeled
// trading costs and before taxes.
type Backtest struct {
	Note string `json:"note"`
	// Months are the month-ends, "2005-01" onward. Each series has one
	// value per month.
	Months []string         `json:"months"`
	Series []BacktestSeries `json:"series"`
}

// BacktestSeries is one line of the backtest.
type BacktestSeries struct {
	Key    string    `json:"key"`
	Label  string    `json:"label"`
	Values []float64 `json:"values"`
}

//go:embed backtest.json
var backtestJSON []byte

// History returns the backtest. It is parsed once; treat it as read-only.
func History() Backtest { return history() }

var history = sync.OnceValue(func() Backtest {
	var b Backtest
	if err := json.Unmarshal(backtestJSON, &b); err != nil {
		panic("paper: the embedded backtest is unusable: " + err.Error())
	}
	return b
})
